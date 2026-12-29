package messages

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// fakePictures keeps files in memory; "bad" is no picture.
type fakePictures struct {
	files map[string]string
	err   error
}

func (f *fakePictures) Save(_ context.Context, id string, r io.Reader) (domain.Picture, error) {
	b, err := io.ReadAll(r)
	if err != nil || string(b) == "bad" {
		return domain.Picture{}, domain.ErrInvalidPicture
	}
	f.files[id] = string(b)
	if string(b) == "wide" {
		return domain.Picture{Type: "image/png", Width: 1200, Height: 630}, nil
	}
	return domain.Picture{Type: "image/png", Width: 4, Height: 3}, nil
}

func (f *fakePictures) SaveFile(_ context.Context, id string, r io.Reader, limit int64) (int64, error) {
	b, err := io.ReadAll(r)
	if int64(len(b)) > limit {
		return 0, domain.ErrFileTooBig
	}
	f.files[id] = string(b)
	return int64(len(b)), err
}

func (f *fakePictures) Open(_ context.Context, id string) (io.ReadSeekCloser, error) {
	b, ok := f.files[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return struct {
		io.ReadSeeker
		io.Closer
	}{strings.NewReader(b), io.NopCloser(nil)}, nil
}

func (f *fakePictures) Remove(_ context.Context, id string) error {
	if f.err == nil {
		delete(f.files, id)
	}
	return f.err
}

// fakeLoose keeps the notes of files no message holds; the fake messages take none away.
type fakeLoose struct {
	due map[string]time.Time
	err error
}

func (f *fakeLoose) AddLoosePicture(_ context.Context, id string, due time.Time) error {
	f.due[id] = due
	return f.err
}

func (f *fakeLoose) LoosePictures(_ context.Context, limit int) ([]string, error) {
	var ids []string
	for _, id := range slices.Sorted(maps.Keys(f.due)) {
		if len(ids) < limit && !f.due[id].After(time.Now()) {
			ids = append(ids, id)
		}
	}
	return ids, f.err
}

func (f *fakeLoose) ForgetLoosePictures(_ context.Context, ids []string) error {
	for _, id := range ids {
		delete(f.due, id)
	}
	return f.err
}

func TestSendPicture(t *testing.T) {
	s, msgs, _ := club(t)
	files, loose := s.pictures.(*fakePictures), s.loose.(*fakeLoose)
	pic := func(nonce, body, file string) (domain.Message, bool, error) {
		return s.Send(ctx, "mem", "gen", Draft{Nonce: nonce, Body: body, Picture: strings.NewReader(file)})
	}
	m, created, err := pic("p1", " ", "png")
	if err != nil || !created || m.Body != "" || m.Picture == nil || m.Picture.Width != 4 || files.files[m.ID] != "png" {
		t.Fatalf("send = %+v, %v, %v", m, created, err)
	}
	if due := loose.due[m.ID]; due.Before(time.Now().Add(PictureTime)) {
		t.Errorf("noted to go at %v, while it may still be coming", due)
	}
	// Sent again: the same message, its file not read again.
	again, created, err := pic("p1", "", "png")
	if err != nil || created || again.ID != m.ID || len(files.files) != 1 {
		t.Errorf("resend = %+v, %v, %v", again, created, err)
	}

	_, _, err = pic("p2", "", "bad")
	is(t, "not a picture", err, domain.ErrInvalidPicture)
	_, _, err = pic("p3", strings.Repeat("x", MaxBody+1), "png")
	is(t, "too long a text", err, ErrInvalidBody)
	_, _, err = s.Send(ctx, "mem", "gen", Draft{Nonce: "p4", GIF: "cat-dance", Picture: strings.NewReader("png")})
	is(t, "with a GIF", err, ErrInvalidBody)
	_, _, err = s.Send(ctx, "out", "gen", Draft{Nonce: "p5", Picture: strings.NewReader("png")})
	is(t, "not a member", err, domain.ErrNotFound)
	if len(files.files) != 1 || len(msgs.msgs) != 1 {
		t.Errorf("%d files, %d messages after refusals", len(files.files), len(msgs.msgs))
	}

	// Its text comes and goes; a message with nothing else keeps some.
	if e, err := s.Edit(ctx, "mem", "gen", m.ID, "look"); err != nil || e.Body != "look" || e.Picture == nil {
		t.Errorf("edit = %+v, %v", e, err)
	}
	_, err = s.Edit(ctx, "mem", "gen", m.ID, "")
	is(t, "its text taken away", err, nil)

	loose.err = errors.New("full")
	_, _, err = pic("p6", "", "png")
	is(t, "no note, no file", err, loose.err)
}

func TestPictureLimit(t *testing.T) {
	s, _, _ := club(t)
	now := time.Now()
	s.sends.Now, s.allSends.Now = func() time.Time { now = now.Add(sendWindow); return now }, func() time.Time { return now }
	for i := range pictureSends {
		if _, _, err := s.Send(ctx, "mem", "gen", Draft{Nonce: strings.Repeat("n", i+1), Picture: strings.NewReader("png")}); err != nil {
			t.Fatalf("picture %d: %v", i+1, err)
		}
	}
	_, _, err := s.Send(ctx, "mem", "gen", Draft{Nonce: "more", Picture: strings.NewReader("png")})
	is(t, "one more", err, domain.ErrLimited)
	_, _, err = s.Send(ctx, "mem", "gen", Draft{Nonce: "text", Body: "text"})
	is(t, "a text still goes", err, nil)
}

func TestReadPicture(t *testing.T) {
	s, _, _ := club(t)
	m, _, err := s.Send(ctx, "mem", "gen", Draft{Nonce: "p", Picture: strings.NewReader("png")})
	is(t, "send", err, nil)
	p, f, err := s.Picture(ctx, "own", "gen", m.ID)
	if err != nil || p.Type != "image/png" {
		t.Fatalf("picture = %+v, %v", p, err)
	}
	if b, _ := io.ReadAll(f); string(b) != "png" {
		t.Errorf("file %q", b)
	}
	_, _, err = s.Picture(ctx, "out", "gen", m.ID)
	is(t, "not a member", err, domain.ErrNotFound)
	_, _, err = s.Picture(ctx, "own", "chat", m.ID)
	is(t, "under another channel", err, domain.ErrNotFound)
	_, _, err = s.Picture(ctx, "own", "gen", send(t, s, "mem", "text").ID)
	is(t, "a message without one", err, domain.ErrNotFound)
}

func TestSweepPictures(t *testing.T) {
	s, _, _ := club(t)
	files, loose := s.pictures.(*fakePictures), s.loose.(*fakeLoose)
	files.files = map[string]string{"gone": "a", "coming": "b", "held": "c"}
	loose.due = map[string]time.Time{"gone": {}, "coming": time.Now().Add(time.Hour), "never came": {}}

	files.err = errors.New("read-only")
	is(t, "a file that stays", s.SweepPictures(ctx), files.err)
	if len(loose.due) != 3 {
		t.Error("forgot a file still there")
	}
	files.err = nil
	// Run sweeps at once, then ends with its context.
	rctx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	stop()
	go func() { s.Run(rctx, slog.New(slog.DiscardHandler)); close(done) }()
	<-done
	if got := slices.Sorted(maps.Keys(files.files)); !slices.Equal(got, []string{"coming", "held"}) || len(loose.due) != 1 {
		t.Errorf("left %v, notes %v", got, loose.due)
	}
	loose.err = errors.New("locked")
	is(t, "no notes", s.SweepPictures(ctx), loose.err)
}
