package sqlite

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

var photo = domain.Picture{Type: "image/jpeg", Width: 40, Height: 20}

// postPicture saves a message of author's with a picture, as sending one does, and returns its id.
func postPicture(t *testing.T, s *Store, channel, author, body string) string {
	t.Helper()
	m := domain.Message{ID: ids.New(), ChannelID: channel, AuthorID: author, Nonce: ids.New(), Body: body, Picture: &photo}
	isKind(t, "note the file", s.AddLoosePicture(context.Background(), m.ID, time.Now().Add(time.Hour)), nil)
	isKind(t, "post", create(s, m), nil)
	return m.ID
}

// postFile is postPicture with another file.
func postFile(t *testing.T, s *Store, channel, author, body string) string {
	t.Helper()
	m := domain.Message{ID: ids.New(), ChannelID: channel, AuthorID: author, Nonce: ids.New(), Body: body, File: &domain.File{Name: "plan.pdf", Size: 7}}
	isKind(t, "note the file", s.AddLoosePicture(context.Background(), m.ID, time.Now().Add(time.Hour)), nil)
	isKind(t, "post", create(s, m), nil)
	return m.ID
}

// loose are the files to remove now.
func loose(t *testing.T, s *Store) []string {
	t.Helper()
	got, err := s.LoosePictures(context.Background(), 100)
	isKind(t, "loose pictures", err, nil)
	slices.Sort(got)
	return got
}

func TestPictureMessages(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana := newUser(t, s, "Ana")
	gen := general(t, s, newCommunity(t, s, ana))

	id := postPicture(t, s, gen, ana, "look")
	if m, err := s.Message(ctx, ana, gen, id); err != nil || m.Picture == nil || *m.Picture != photo || m.Body != "look" {
		t.Fatalf("message %+v, %v", m, err)
	}
	re := post(t, s, gen, ana, "nice", id)
	if m, err := s.Message(ctx, ana, gen, re); err != nil || !m.ReplyTo.Picture || m.Picture != nil {
		t.Errorf("reply %+v, %v", m, err)
	}
	if n := count(t, s, "loose_pictures", "1 = ?", 1); n != 0 {
		t.Errorf("%d notes left once the message holds its file", n)
	}
	// Its text goes, its picture stays.
	isKind(t, "edit", edit(s, gen, id, ana, ""), nil)
	if m, _ := s.Message(ctx, ana, gen, id); m.Picture == nil || len(loose(t, s)) != 0 {
		t.Errorf("edited: %+v", m)
	}

	// Never noted, or swept already: no message without its file.
	m := domain.Message{ID: ids.New(), ChannelID: gen, AuthorID: ana, Nonce: ids.New(), Picture: &photo}
	isKind(t, "a file swept", create(s, m), domain.ErrNotFound)
	_, err := s.Message(ctx, ana, gen, m.ID)
	isKind(t, "its message", err, domain.ErrNotFound)

	// Being sent, it is left alone until it is due.
	isKind(t, "note", s.AddLoosePicture(ctx, "sending", time.Now().Add(time.Hour)), nil)
	isKind(t, "note", s.AddLoosePicture(ctx, "abandoned", time.Now().Add(-time.Second)), nil)
	if got := loose(t, s); !slices.Equal(got, []string{"abandoned"}) {
		t.Errorf("due: %v", got)
	}
	isKind(t, "forget", s.ForgetLoosePictures(ctx, []string{"abandoned"}), nil)
	if got := loose(t, s); len(got) != 0 {
		t.Errorf("forgotten: %v", got)
	}
}

func TestFileMessages(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana := newUser(t, s, "Ana")
	gen := general(t, s, newCommunity(t, s, ana))
	id := postFile(t, s, gen, ana, "")
	if m, err := s.Message(ctx, ana, gen, id); err != nil || m.File == nil || *m.File != (domain.File{Name: "plan.pdf", Size: 7}) || m.Picture != nil {
		t.Fatalf("message %+v, %v", m, err)
	}
	re := post(t, s, gen, ana, "thanks", id)
	if m, err := s.Message(ctx, ana, gen, re); err != nil || m.ReplyTo.File != "plan.pdf" || m.File != nil {
		t.Errorf("reply %+v, %v", m, err)
	}
	if n := count(t, s, "loose_pictures", "1 = ?", 1); n != 0 {
		t.Errorf("%d notes left once the message holds its file", n)
	}
	m := domain.Message{ID: ids.New(), ChannelID: gen, AuthorID: ana, Nonce: ids.New(), File: &domain.File{Name: "x"}}
	isKind(t, "a file swept", create(s, m), domain.ErrNotFound)
}

// Whatever takes a message away gives its picture or its file up: deleting it, its channel, its community, its author's
// account by any way, and a conversation no one is left in.
func TestPicturesGo(t *testing.T) {
	ctx := context.Background()
	for name, del := range map[string]func(s *Store, club, gen, ana, bo, id string) error{
		"message":   func(s *Store, _, gen, ana, _, id string) error { return del(s, gen, id, ana) },
		"channel":   func(s *Store, _, gen, _, _, _ string) error { return s.DeleteChannel(ctx, gen) },
		"community": func(s *Store, club, _, _, _, _ string) error { return s.DeleteCommunity(ctx, club) },
		"account":   func(s *Store, _, _, ana, _, _ string) error { return s.DeleteUser(ctx, ana) },
		"at kipitid": func(s *Store, _, _, _, _, _ string) error {
			return s.People(idp).DeleteUser(ctx, "sub-ana")
		},
		"leaving": func(s *Store, _, _, ana, _, _ string) error { return s.LeaveUser(ctx, ana) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
			_, err := s.LinkIdentity(ctx, accounts.ExternalIdentity{UserID: ana, Issuer: idp, Subject: "sub-ana"})
			isKind(t, "link", err, nil)
			club := newCommunity(t, s, bo)
			gen := general(t, s, club)
			member(t, s, club, bo, ana)
			id := postPicture(t, s, gen, ana, "")
			file := postFile(t, s, gen, ana, "")
			post(t, s, gen, ana, "text", "")
			if name == "message" {
				isKind(t, "the file's", del(s, club, gen, ana, bo, file), nil)
			}
			isKind(t, name, del(s, club, gen, ana, bo, id), nil)
			if got := loose(t, s); !slices.Equal(got, []string{id, file}) { // ids sort by when they were made
				t.Errorf("to remove: %v, want %s and %s", got, id, file)
			}
		})
	}
}
