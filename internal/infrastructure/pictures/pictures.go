// Package pictures keeps the messages' pictures and other files, in a directory of the local disk or in an S3 bucket
// (s3.go). A picture is copied part by part as it comes, never held whole nor decoded, leaving out the parts that aren't
// the picture (clean.go); any other file goes as it is. Neither may fill the disk (disk.go).
package pictures

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// Dir is the directory the files are in, made with the first one.
type Dir string

var _ domain.PictureStore = Dir("")

func (d Dir) path(id string) string { return filepath.Join(string(d), id) }

func (d Dir) Save(_ context.Context, id string, r io.Reader) (p domain.Picture, err error) {
	err = d.write(id, r, func(r io.Reader, f *os.File) error {
		if p, err = clean(bufio.NewReaderSize(&capped{r, domain.MaxPictureBytes, domain.ErrPictureTooBig}, 32<<10), f); err != nil {
			return err
		}
		switch {
		case p.Width <= 0 || p.Height <= 0:
			return domain.ErrInvalidPicture
		case p.Width > domain.MaxPictureSide || p.Height > domain.MaxPictureSide || p.Width*p.Height > domain.MaxPicturePixels:
			return domain.ErrPictureTooLarge
		}
		return nil
	})
	return p, err
}

func (d Dir) SaveFile(_ context.Context, id string, r io.Reader, limit int64) (size int64, err error) {
	err = d.write(id, r, func(r io.Reader, f *os.File) error {
		size, err = io.Copy(f, &capped{r, limit, domain.ErrFileTooBig})
		return err
	})
	return size, err
}

// write makes the file id with what fill copies of r to it, while the disk has room; none is left when it fails.
func (d Dir) write(id string, r io.Reader, fill func(io.Reader, *os.File) error) (err error) {
	if err := os.MkdirAll(string(d), 0o700); err != nil {
		return full(err)
	}
	f, err := os.OpenFile(d.path(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return full(err)
	}
	defer func() {
		err = full(errors.Join(err, f.Close()))
		if err != nil {
			_ = os.Remove(f.Name())
		}
	}()
	if err := fill(&roomy{r: r, dir: string(d)}, f); err != nil {
		return err
	}
	return f.Sync() // on the disk before the message that shows it
}

func (d Dir) Open(_ context.Context, id string) (io.ReadSeekCloser, error) {
	f, err := os.Open(d.path(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, domain.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	return f, nil
}

func (d Dir) Remove(_ context.Context, id string) error {
	if err := os.Remove(d.path(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// capped reads left bytes of r at most: the error past them.
type capped struct {
	r    io.Reader
	left int64
	past error
}

func (c *capped) Read(p []byte) (int, error) {
	n, err := c.r.Read(p[:min(int64(len(p)), c.left+1)])
	if int64(n) > c.left {
		return 0, c.past
	}
	c.left -= int64(n)
	return n, err
}
