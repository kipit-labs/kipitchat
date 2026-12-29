package sqlite

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

var roses = domain.Preview{URL: "https://site/roses", Site: "site", Title: "Roses", Text: "Red", Picture: &photo}

// preview saves roses for message id, whose body is body, with a picture's file, and returns that file's id.
func preview(t *testing.T, s *Store, channel, id, body string, due time.Time) (string, error) {
	t.Helper()
	p := roses
	p.PictureID = ids.New()
	isKind(t, "note the file", s.AddLoosePicture(context.Background(), p.PictureID, time.Now().Add(-time.Second)), nil)
	return p.PictureID, s.SavePreview(context.Background(), domain.Message{ID: id, ChannelID: channel, Body: body}, p, due)
}

// A preview is saved for the message its link was read from, not one changed or gone since, and shows with it.
func TestPreviews(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
	club := newCommunity(t, s, ana)
	gen := general(t, s, club)
	member(t, s, club, ana, bo)
	id := post(t, s, gen, ana, "roses", "")
	later := time.Now().Add(time.Hour)

	stale, err := preview(t, s, gen, id, "tulips", later)
	isKind(t, "of a body since changed", err, domain.ErrNotFound)
	_, err = preview(t, s, "elsewhere", id, "roses", later)
	isKind(t, "in another channel", err, domain.ErrNotFound)
	if got := loose(t, s); !slices.Contains(got, stale) {
		t.Errorf("its picture isn't to go: %v", got)
	}
	isKind(t, "forget", s.ForgetLoosePictures(ctx, loose(t, s)), nil)

	pic, err := preview(t, s, gen, id, "roses", later)
	isKind(t, "save", err, nil)
	ms, err := s.Messages(ctx, bo, gen, "", "", 10)
	if err != nil || len(ms) != 1 || ms[0].Preview == nil || ms[0].Preview.Title != "Roses" || *ms[0].Preview.Picture != photo || ms[0].Preview.PictureID != pic {
		t.Fatalf("history %+v, %v", ms, err)
	}
	if got := loose(t, s); len(got) != 0 {
		t.Errorf("to remove: %v", got)
	}
	_, err = preview(t, s, gen, id, "roses", later)
	isKind(t, "a second one", err, domain.ErrNotFound)
	isKind(t, "forget", s.ForgetLoosePictures(ctx, loose(t, s)), nil)

	isKind(t, "removed by another", s.RemovePreview(ctx, gen, id, bo), domain.ErrNotFound)
	isKind(t, "removed", s.RemovePreview(ctx, gen, id, ana), nil)
	if m, _ := s.Message(ctx, ana, gen, id); m.Preview != nil || !slices.Equal(loose(t, s), []string{pic}) {
		t.Errorf("removed: %+v, loose %v", m.Preview, loose(t, s))
	}
}

// A preview and its picture go with the message, however it goes, and in time.
func TestPreviewsGo(t *testing.T) {
	ctx := context.Background()
	for name, del := range map[string]func(s *Store, gen, ana, id string) error{
		"message": func(s *Store, gen, ana, id string) error { return del(s, gen, id, ana) },
		"channel": func(s *Store, gen, _, _ string) error { return s.DeleteChannel(ctx, gen) },
		"account": func(s *Store, _, ana, _ string) error { return s.LeaveUser(ctx, ana) },
		"time":    func(s *Store, _, _, _ string) error { return s.DropPreviews(ctx) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
			club := newCommunity(t, s, bo)
			gen := general(t, s, club)
			member(t, s, club, bo, ana)
			kept := post(t, s, gen, bo, "roses", "")
			keptPic, err := preview(t, s, gen, kept, "roses", time.Now().Add(time.Hour))
			isKind(t, "save", err, nil)
			id := post(t, s, gen, ana, "roses", "")
			pic, err := preview(t, s, gen, id, "roses", time.Now().Add(-time.Second))
			isKind(t, "save", err, nil)
			isKind(t, name, del(s, gen, ana, id), nil)
			want := []string{pic}
			if name == "channel" {
				want = []string{keptPic, pic}
			}
			if got := loose(t, s); !slices.Equal(got, want) {
				t.Errorf("to remove: %v, want %v", got, want)
			}
			if n := count(t, s, "previews", "message_id = ?", id); n != 0 {
				t.Error("the preview is left")
			}
		})
	}
}
