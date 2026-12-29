package messages

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// A file is sent with a text or none, its name cleaned, and read by those in the channel; one too big says the limit,
// and none goes where files are off.
func TestFile(t *testing.T) {
	ctx := context.Background()
	s, _, _ := club(t)
	send := func(who, nonce, file string) (domain.Message, error) {
		m, _, err := s.Send(ctx, who, "gen", Draft{Nonce: nonce, File: strings.NewReader(file), FileName: "../plan?.pdf"})
		return m, err
	}
	m, err := send("mem", "f1", "content")
	if err != nil || m.File == nil || *m.File != (domain.File{Name: "plan_.pdf", Size: 7}) {
		t.Fatalf("sent %+v, %v", m.File, err)
	}
	got, f, err := s.File(ctx, "own", "gen", m.ID)
	if err != nil || got != *m.File {
		t.Fatalf("file %+v, %v", got, err)
	}
	if b, _ := io.ReadAll(f); string(b) != "content" {
		t.Errorf("read %q", b)
	}
	_, _, err = s.File(ctx, "out", "gen", m.ID)
	is(t, "an outsider's", err, domain.ErrNotFound)
	_, _, err = s.Picture(ctx, "own", "gen", m.ID)
	is(t, "as a picture", err, domain.ErrNotFound)
	if _, err := s.Edit(ctx, "mem", "gen", m.ID, ""); err != nil {
		t.Errorf("no text beside a file: %v", err)
	}

	_, err = send("mem", "f2", strings.Repeat("x", 2<<20+1))
	var e *domain.Error
	if !errors.As(err, &e) || e.Code != "file_too_big" || e.Params["max_mb"] != int64(2) {
		t.Errorf("too big: %v", err)
	}
	_, _, err = s.Send(ctx, "mem", "gen", Draft{Nonce: "f3", GIF: "cat-dance", File: strings.NewReader("x")})
	is(t, "with a GIF", err, ErrInvalidBody)
	_, err = send("out", "f4", "x")
	is(t, "from an outsider", err, domain.ErrNotFound)
	s.maxFile = 0
	_, err = send("mem", "f5", "x")
	is(t, "files off", err, domain.ErrFilesOff)
}
