package gifs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// provider is a fake GIF provider knowing one GIF, "cat-dance"; asked counts its calls.
type provider struct{ asked int }

var cat = domain.GIF{Slug: "cat-dance", Width: 498, Height: 280, Title: "Cat"}

func (p *provider) Search(_ context.Context, q string, _ int) ([]domain.GIF, error) {
	p.asked++
	if q == "" || q == "cat" {
		return []domain.GIF{cat}, nil
	}
	return nil, nil
}

func (p *provider) GIF(_ context.Context, slug string) (domain.GIF, error) {
	p.asked++
	if slug == cat.Slug {
		return cat, nil
	}
	return domain.GIF{}, domain.ErrNotFound
}

func (p *provider) Media(_ context.Context, slug, _ string) (domain.GIFMedia, error) {
	p.asked++
	if slug != cat.Slug {
		return domain.GIFMedia{}, domain.ErrNotFound
	}
	return domain.GIFMedia{Body: io.NopCloser(strings.NewReader("gif")), Type: "image/webp", Size: 3}, nil
}

func code(err error) string {
	if e, ok := errors.AsType[*domain.Error](err); ok {
		return e.Code
	}
	return ""
}

// Without a provider, every call says GIFs are off, and nothing is asked of anyone.
func TestOff(t *testing.T) {
	s := NewService(nil)
	if s.On() {
		t.Error("on without a provider")
	}
	_, err := s.Search(context.Background(), "me", "", 1)
	_, err2 := s.GIF(context.Background(), "me", "cat-dance")
	_, err3 := s.Media(context.Background(), "me", "cat-dance", domain.GIFMedium)
	for _, err := range []error{err, err2, err3} {
		if code(err) != "gifs_off" || !domain.IsKind(err, domain.ErrNotFound) {
			t.Errorf("off: %v", err)
		}
	}
}

func TestSearch(t *testing.T) {
	p := &provider{}
	s := NewService(p)
	if got, err := s.Search(context.Background(), "me", "  cat ", 1); err != nil || len(got) != 1 || got[0] != cat {
		t.Errorf("search: %v %v", got, err)
	}
	for _, c := range []struct {
		q    string
		page int
	}{{strings.Repeat("é", MaxQuery+1), 1}, {"", 0}, {"", MaxPage + 1}} {
		if _, err := s.Search(context.Background(), "me", c.q, c.page); !domain.IsKind(err, domain.ErrInvalid) {
			t.Errorf("%q page %d: %v", c.q, c.page, err)
		}
	}
	if p.asked != 1 {
		t.Errorf("asked %d times", p.asked)
	}
}

// 30 searches a minute a person; the others search on.
func TestSearchLimit(t *testing.T) {
	s := NewService(&provider{})
	for range searches {
		if _, err := s.Search(context.Background(), "me", "", 1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Search(context.Background(), "me", "", 1); code(err) != "rate_limited" {
		t.Errorf("past the limit: %v", err)
	}
	if _, err := s.Search(context.Background(), "other", "", 1); err != nil {
		t.Errorf("another person: %v", err)
	}
}

// A message's GIF is one the provider has; a slug that can't be one isn't asked for.
func TestGIF(t *testing.T) {
	p := &provider{}
	s := NewService(p)
	if g, err := s.GIF(context.Background(), "me", "cat-dance"); err != nil || g != cat {
		t.Errorf("GIF: %v %v", g, err)
	}
	for _, slug := range []string{"no-such", "", "../../etc", "https://evil.example/x.gif", strings.Repeat("a", 129)} {
		if _, err := s.GIF(context.Background(), "me", slug); code(err) != "invalid_gif" {
			t.Errorf("%q: %v", slug, err)
		}
	}
	if p.asked != 2 {
		t.Errorf("asked %d times", p.asked)
	}
}

func TestMedia(t *testing.T) {
	p := &provider{}
	s := NewService(p)
	m, err := s.Media(context.Background(), "me", "cat-dance", domain.GIFMedium)
	if err != nil || m.Type != "image/webp" {
		t.Fatalf("media: %v %v", m, err)
	}
	m.Body.Close()
	for _, c := range [][2]string{{"cat-dance", "x.html"}, {"cat-dance", "../md.webp"}, {"a/b", domain.GIFMedium}} {
		if _, err := s.Media(context.Background(), "me", c[0], c[1]); !domain.IsKind(err, domain.ErrNotFound) {
			t.Errorf("%v: %v", c, err)
		}
	}
	if p.asked != 1 {
		t.Errorf("asked %d times", p.asked)
	}
	for range files - 1 {
		if m, err := s.Media(context.Background(), "me", "cat-dance", domain.GIFSmall); err == nil {
			m.Body.Close()
		}
	}
	if _, err := s.Media(context.Background(), "me", "cat-dance", domain.GIFSmall); code(err) != "rate_limited" {
		t.Errorf("past the limit: %v", err)
	}
}

// At most MaxStreams files stream at once, everyone's together; past them, ErrBusy, until one closes.
func TestStreamsCap(t *testing.T) {
	s := NewService(&provider{})
	var open []domain.GIFMedia
	for i := range MaxStreams {
		m, err := s.Media(context.Background(), fmt.Sprint("p", i), "cat-dance", domain.GIFMedium)
		if err != nil {
			t.Fatal(err)
		}
		open = append(open, m)
	}
	_, err := s.Media(context.Background(), "late", "cat-dance", domain.GIFMedium)
	if code(err) != "gifs_busy" || !domain.IsKind(err, domain.ErrUnavailable) {
		t.Fatalf("past the cap: %v", err)
	}
	open[0].Body.Close()
	open[0].Body.Close() // twice gives back one token
	m, err := s.Media(context.Background(), "late", "cat-dance", domain.GIFMedium)
	if err != nil {
		t.Fatalf("after one closed: %v", err)
	}
	m.Body.Close()
	if _, err := s.Media(context.Background(), "late", "no-such", domain.GIFMedium); !domain.IsKind(err, domain.ErrNotFound) {
		t.Fatalf("a failed file: %v", err)
	}
	// A failed file gave its token back: one is still free.
	if m, err := s.Media(context.Background(), "late", "cat-dance", domain.GIFMedium); err != nil {
		t.Fatalf("a token lost to a failure: %v", err)
	} else {
		m.Body.Close()
	}
}
