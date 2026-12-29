package pictures

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"syscall"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/pictures/s3test"
)

// A file is kept to the byte, whatever it is, up to the limit; past it nothing stays.
func TestSaveFile(t *testing.T) {
	d := Dir(t.TempDir())
	in := strings.Repeat("<script>", 5000)
	if n, err := d.SaveFile(t.Context(), "a", strings.NewReader(in), int64(len(in))); err != nil || n != int64(len(in)) || string(read(t, d, "a")) != in {
		t.Errorf("save: %d, %v", n, err)
	}
	if _, err := d.SaveFile(t.Context(), "b", strings.NewReader(in), int64(len(in))-1); !errors.Is(err, domain.ErrFileTooBig) || onDisk(t, d) != 1 {
		t.Errorf("too big: %v, %d files", err, onDisk(t, d))
	}
	if n, err := d.SaveFile(t.Context(), "c", strings.NewReader(""), 1); err != nil || n != 0 {
		t.Errorf("empty: %d, %v", n, err)
	}
	cut := io.MultiReader(strings.NewReader("half"), errReader{io.ErrUnexpectedEOF})
	if _, err := d.SaveFile(t.Context(), "d", cut, 100); err == nil || onDisk(t, d) != 2 {
		t.Errorf("cut short: %v, %d files", err, onDisk(t, d))
	}
}

type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }

// A disk that fills up while a file comes, or was full before it, refuses it, a picture too, and keeps nothing of it.
func TestFullDisk(t *testing.T) {
	real, free := freeSpace, uint64(keepFree+3<<20)
	t.Cleanup(func() { freeSpace = real })
	freeSpace = func(string) (uint64, error) { free -= checkEvery; return free, nil }
	d := Dir(t.TempDir())
	if _, err := d.SaveFile(t.Context(), "a", bytes.NewReader(make([]byte, 1<<20)), 10<<20); err != nil {
		t.Errorf("with room: %v", err)
	}
	if _, err := d.SaveFile(t.Context(), "b", bytes.NewReader(make([]byte, 5<<20)), 10<<20); !errors.Is(err, domain.ErrDiskFull) {
		t.Errorf("filling up: %v", err)
	}
	if _, err := d.Save(t.Context(), "c", bytes.NewReader(pngOf(t, 4, 3))); !errors.Is(err, domain.ErrDiskFull) {
		t.Errorf("a picture: %v", err)
	}
	if _, err := newS3(t, s3test.New(t).URL, "pics", d).SaveFile(t.Context(), "d", strings.NewReader("x"), 1); !errors.Is(err, domain.ErrDiskFull) {
		t.Errorf("on its way to a bucket: %v", err)
	}
	freeSpace = func(string) (uint64, error) { return 0, errors.New("no disk") }
	if _, err := d.SaveFile(t.Context(), "e", strings.NewReader("x"), 1); err == nil {
		t.Error("saved without knowing the room left")
	}
	if n := onDisk(t, d); n != 1 {
		t.Errorf("%d files left", n)
	}
	for _, err := range []error{syscall.ENOSPC, syscall.EDQUOT} { // filled by something else between two looks
		if !errors.Is(full(fmt.Errorf("write: %w", err)), domain.ErrDiskFull) {
			t.Errorf("%v isn't a full disk", err)
		}
	}
}

// A file goes to the bucket in one request, leaving none on the disk, and comes back as it was.
func TestS3File(t *testing.T) {
	b, disk := s3test.New(t), Dir(t.TempDir())
	s := newS3(t, b.URL, "pics", disk)
	in := bytes.Repeat([]byte("0123456789abcdef"), 20<<20/16) // past the size a client would cut in parts
	if n, err := s.SaveFile(t.Context(), "a", bytes.NewReader(in), 32<<20); err != nil || n != int64(len(in)) || onDisk(t, disk) != 0 {
		t.Fatalf("save: %d, %v, %d files on the disk", n, err, onDisk(t, disk))
	}
	if !bytes.Equal(read(t, s, "a"), in) {
		t.Error("not the file sent")
	}
	if _, err := s.SaveFile(t.Context(), "b", bytes.NewReader(in), 10); !errors.Is(err, domain.ErrFileTooBig) || len(b.Keys()) != 1 {
		t.Errorf("too big: %v, %v", err, b.Keys())
	}
	b.Down(true)
	if _, err := s.SaveFile(t.Context(), "c", strings.NewReader("x"), 1); err == nil || onDisk(t, disk) != 0 {
		t.Errorf("a bucket down: %v", err)
	}
}
