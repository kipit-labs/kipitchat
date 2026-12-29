package pictures

import (
	"bytes"
	"errors"
	"io"
	"os"
	"slices"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/pictures/s3test"
)

func newS3(t *testing.T, url, bucket string, disk Dir) domain.PictureStore {
	t.Helper()
	s, err := NewS3(S3Config{Endpoint: url, Bucket: bucket, AccessKey: "id", SecretKey: "secret", Region: "us-east-1"}, disk)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func onDisk(t *testing.T, d Dir) int {
	t.Helper()
	es, err := os.ReadDir(string(d))
	if err != nil {
		t.Fatal(err)
	}
	return len(es)
}

func read(t *testing.T, s domain.PictureStore, id string) []byte {
	t.Helper()
	f, err := s.Open(t.Context(), id)
	if err != nil {
		t.Fatalf("open %s: %v", id, err)
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A picture goes to the bucket, cleaned as on the disk, where nothing stays; removed, twice even, it is gone.
func TestS3(t *testing.T) {
	b, disk, pic := s3test.New(t), Dir(t.TempDir()), pngOf(t, 40, 20)
	s := newS3(t, b.URL, "pics", disk)
	in := slices.Concat(pic[:33], pngChunk("tEXt", secret), pic[33:])
	p, err := s.Save(t.Context(), "a", bytes.NewReader(in))
	if err != nil || p != (domain.Picture{Type: "image/png", Width: 40, Height: 20}) {
		t.Fatalf("save: %+v, %v", p, err)
	}
	if got := b.Keys(); !slices.Equal(got, []string{"pictures/a"}) || onDisk(t, disk) != 0 {
		t.Errorf("bucket %v, %d files on the disk", got, onDisk(t, disk))
	}
	if !bytes.Equal(read(t, s, "a"), pic) {
		t.Error("not the picture alone")
	}
	for range 2 {
		if err := s.Remove(t.Context(), "a"); err != nil || len(b.Keys()) != 0 {
			t.Errorf("remove: %v, %v", err, b.Keys())
		}
	}
	if _, err := s.Open(t.Context(), "a"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("open what is gone: %v", err)
	}
	if _, err := s.Save(t.Context(), "b", bytes.NewReader([]byte("<svg xmlns='x'/>"))); !errors.Is(err, domain.ErrInvalidPicture) || len(b.Keys()) != 0 {
		t.Errorf("no picture: %v, %v", err, b.Keys())
	}
}

// Pictures kept on the disk before there was a bucket are still served, and removed.
func TestS3OverADisk(t *testing.T) {
	b, disk, pic := s3test.New(t), Dir(t.TempDir()), pngOf(t, 4, 3)
	if _, err := disk.Save(t.Context(), "old", bytes.NewReader(pic)); err != nil {
		t.Fatal(err)
	}
	s := newS3(t, b.URL, "pics", disk)
	if !bytes.Equal(read(t, s, "old"), pic) {
		t.Error("the old picture isn't served")
	}
	if err := s.Remove(t.Context(), "old"); err != nil || onDisk(t, disk) != 0 {
		t.Errorf("remove: %v, %d files left", err, onDisk(t, disk))
	}
}

// A bucket that refuses is an error to see, not a picture nobody has, and leaves nothing on the disk.
func TestS3Refuses(t *testing.T) {
	b, disk, pic := s3test.New(t), Dir(t.TempDir()), pngOf(t, 4, 3)
	b.Down(true)
	s := newS3(t, b.URL, "pics", disk)
	if _, err := s.Save(t.Context(), "a", bytes.NewReader(pic)); err == nil || onDisk(t, disk) != 0 {
		t.Errorf("save: %v, %d files left", err, onDisk(t, disk))
	}
	if _, err := s.Open(t.Context(), "a"); err == nil || errors.Is(err, domain.ErrNotFound) {
		t.Errorf("open: %v", err)
	}
	if err := s.Remove(t.Context(), "a"); err == nil {
		t.Error("removed from a bucket that refuses")
	}
	b.Down(false)
	if _, err := newS3(t, b.URL, "nope", disk).Save(t.Context(), "a", bytes.NewReader(pic)); err == nil {
		t.Error("saved in no bucket")
	}
}

func TestNewS3Refused(t *testing.T) {
	for _, endpoint := range []string{"", "garage:3900", "ftp://garage", "http://user:pw@garage", "http://garage/path", "://"} {
		if _, err := NewS3(S3Config{Endpoint: endpoint, Bucket: "pics", AccessKey: "id", SecretKey: "s"}, ""); err == nil {
			t.Errorf("%q accepted", endpoint)
		}
	}
}
