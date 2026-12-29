package messages

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

func TestLink(t *testing.T) {
	for body, want := range map[string]string{
		"no link": "", "see https://a.example/x?y=1.": "https://a.example/x?y=1", "http://a.example then https://b.example": "http://a.example",
		"[this](https://a.example/) one": "https://a.example/", "[@Bo]( https://a.example/ )": "https://a.example/", "mailto:a@b.example": "",
		"mailto:a@b.example https://a.example": "https://a.example", "`https://a.example`": "", "```\nhttps://a.example\n```": "",
		"**https://a.example/b**": "https://a.example/b", "**[b](https://a.example/b)**": "https://a.example/b", "HTTPS://A.example": "HTTPS://A.example",
		"nothttps://a.example": "", "https://user:pw@a.example": "", "ftp://a.example": "", "https://a.example/\u202egnp": "https://a.example/gnp",
	} {
		if got := Link(body); got != want {
			t.Errorf("Link(%q) = %q, want %q", body, got, want)
		}
	}
}

// fakePages reads "https://site/<title>"; one named "slow" waits for its context.
type fakePages struct {
	mu   sync.Mutex
	read []string
	now  int
	most int
}

func (f *fakePages) Page(ctx context.Context, link string) (domain.Page, error) {
	f.mu.Lock()
	f.read = append(f.read, link)
	f.now++
	f.most = max(f.most, f.now)
	f.mu.Unlock()
	defer func() { f.mu.Lock(); f.now--; f.mu.Unlock() }()
	name := link[strings.LastIndex(link, "/")+1:]
	switch name {
	case "slow":
		<-ctx.Done()
		return domain.Page{}, ctx.Err()
	case "broken":
		return domain.Page{}, errors.New("no page")
	}
	return domain.Page{Site: "site", Title: name, Picture: "https://site/" + name + ".png"}, nil
}

func (f *fakePages) Picture(_ context.Context, link string) (io.ReadCloser, error) {
	switch {
	case strings.HasSuffix(link, "/lost.png"):
		return nil, errors.New("no picture")
	case strings.HasSuffix(link, "/odd.png"):
		return io.NopCloser(strings.NewReader("bad")), nil
	case strings.HasSuffix(link, "/dot.png"):
		return io.NopCloser(strings.NewReader("png")), nil
	}
	return io.NopCloser(strings.NewReader("wide")), nil
}

// previewed has a service reading links; told are the previews it said there are, by their title.
func previewed(t *testing.T) (*Service, *fakePages, func() []domain.Preview) {
	t.Helper()
	s, _, _ := club(t)
	pages := &fakePages{}
	var mu sync.Mutex
	var told []domain.Preview
	s.PreviewLinks(pages, func(_ domain.Message, p domain.Preview) { mu.Lock(); told = append(told, p); mu.Unlock() })
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	go s.Run(ctx, slog.New(slog.DiscardHandler))
	synctest.Wait() // its first sweep reads the fakes, which nothing locks
	return s, pages, func() []domain.Preview {
		synctest.Wait()
		mu.Lock()
		defer mu.Unlock()
		out := told
		told = nil
		return out
	}
}

func post(t *testing.T, s *Service, who, body string) domain.Message {
	t.Helper()
	m := send(t, s, who, body)
	s.Preview(m)
	return m
}

// A link's page is read once the message is sent, and told; one that can't be read tells nothing, and a picture that
// can't be had leaves the rest.
func TestPreview(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		s, pages, told := previewed(t)
		m := post(t, s, "mem", "look https://site/roses")
		got := told()
		if len(got) != 1 || got[0].URL != "https://site/roses" || got[0].Title != "roses" || got[0].Picture == nil || got[0].PictureID == "" {
			t.Fatalf("told %+v", got)
		}
		p, f, err := s.PreviewPicture(ctx, "own", "gen", m.ID)
		if err != nil || p.Title != "roses" {
			t.Fatalf("picture: %+v, %v", p, err)
		}
		if b, _ := io.ReadAll(f); string(b) != "wide" {
			t.Errorf("picture %q", b)
		}
		_, _, err = s.PreviewPicture(ctx, "out", "gen", m.ID)
		is(t, "an outsider's", err, domain.ErrNotFound)

		for _, name := range []string{"lost", "odd", "dot"} {
			m := post(t, s, "adm", "https://site/"+name)
			if got := told(); len(got) != 1 || got[0].Picture != nil || got[0].PictureID != "" {
				t.Errorf("%s: %+v", name, got)
			}
			_, _, err = s.PreviewPicture(ctx, "own", "gen", m.ID)
			is(t, "no picture", err, domain.ErrNotFound)
		}
		post(t, s, "own", "https://site/broken")
		post(t, s, "own", "no link")
		if got := told(); got != nil {
			t.Errorf("told %+v", got)
		}
		if n := len(pages.read); n != 5 {
			t.Errorf("%d pages read: %v", n, pages.read)
		}
	})
}

// Its sender alone removes a preview; an edit brings it back for another link only.
func TestRemovePreview(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		s, _, told := previewed(t)
		m := post(t, s, "mem", "https://site/roses")
		told()
		_, err := s.RemovePreview(ctx, "own", "gen", m.ID)
		is(t, "someone else's", err, domain.ErrForbidden)
		_, err = s.RemovePreview(ctx, "out", "gen", m.ID)
		is(t, "from outside", err, domain.ErrNotFound)
		_, err = s.RemovePreview(ctx, "mem", "gen", m.ID)
		is(t, "one's own", err, nil)
		_, err = s.RemovePreview(ctx, "mem", "gen", m.ID)
		is(t, "again", err, domain.ErrNotFound)

		edit := func(body string) domain.Message {
			t.Helper()
			m, err := s.Edit(ctx, "mem", "gen", m.ID, body)
			is(t, "edit", err, nil)
			s.Preview(m)
			return m
		}
		edit("these: https://site/roses")
		if got := told(); got != nil {
			t.Errorf("the same link: %+v", got)
		}
		edit("https://site/tulips")
		if got := told(); len(got) != 1 || got[0].Title != "tulips" {
			t.Errorf("another link: %+v", got)
		}
		if m := edit("no link"); m.Preview != nil {
			t.Errorf("the link gone: %+v", m.Preview)
		}
	})
}

// Slow pages hold a few workers for a few seconds, and what waits is counted; a person's links too.
func TestPreviewLimits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, pages, _ := previewed(t)
		for i := range previewQueue + 20 {
			s.Preview(domain.Message{AuthorID: string(rune('a' + i)), Link: "https://site/slow"})
			synctest.Wait()
		}
		if pages.most != previewWorkers || len(s.previewing) != previewQueue {
			t.Errorf("%d at once, %d waiting", pages.most, len(s.previewing))
		}
	})
	synctest.Test(t, func(t *testing.T) {
		s, pages, told := previewed(t)
		for range previews + 5 {
			s.Preview(domain.Message{AuthorID: "mem", Link: "https://site/broken"})
			told()
		}
		if len(pages.read) != previews {
			t.Errorf("%d pages read for one person", len(pages.read))
		}
	})
	s, _, _ := club(t) // previews off
	s.Preview(domain.Message{AuthorID: "mem", Link: "https://site/x"})
}
