package sqlite

import (
	"context"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"
	"github.com/kipit-labs/kipitid/social/socialtest"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

func TestFriendships(t *testing.T) {
	socialtest.Run(t, func(t *testing.T) socialtest.Fixture {
		s := newStore(t)
		return socialtest.Fixture{Repo: s, NewPerson: func(name string, _ social.Visibility) string { return newUser(t, s, name) }}
	})
}

// befriend makes a ask b, and b accept when accepted.
func befriend(t *testing.T, s *Store, a, b string, accepted bool) {
	t.Helper()
	ctx := context.Background()
	isKind(t, "request", s.CreateFriendship(ctx, social.Friendship{RequesterID: a, AddresseeID: b, CreatedAt: time.Now()}), nil)
	if accepted {
		isKind(t, "accept", s.AcceptFriendship(ctx, a, b, time.Now()), nil)
	}
}

// A link moves the friendships of the person the sync made onto the account, whichever side asked.
func TestHandOverFriendships(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	if err := s.People(idp).UpsertUser(ctx, client.User{Subject: "sub-ana", Name: "Ana K"}); err != nil {
		t.Fatal(err)
	}
	person, _ := bySubject(s, "sub-ana")
	bo, cy := newUser(t, s, "bo"), newUser(t, s, "cy")
	befriend(t, s, person.ID, bo, true)
	befriend(t, s, cy, person.ID, false)
	ana := newUser(t, s, "ana")
	isKind(t, "link", s.HandOver(ctx, accounts.ExternalIdentity{UserID: ana, Issuer: idp, Subject: "sub-ana"}), nil)
	if f, err := s.GetFriendship(ctx, ana, bo); err != nil || !f.Accepted || f.RequesterID != ana {
		t.Errorf("with bo = %+v, %v", f, err)
	}
	if f, err := s.GetFriendship(ctx, ana, cy); err != nil || f.Accepted || f.RequesterID != cy || f.AddresseeID != ana {
		t.Errorf("with cy = %+v, %v", f, err)
	}
}

// Leaving kipitchat keeps the friendships: they are kipitid's, and the person stays in its world.
func TestLeaveKeepsFriendships(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := linked(t, s, "ana@example.com", "Ana", "sub-ana"), linked(t, s, "bo@example.com", "Bo", "sub-bo")
	befriend(t, s, ana.ID, bo.ID, true)
	isKind(t, "leave", s.LeaveUser(ctx, ana.ID), nil)
	if f, err := s.GetFriendship(ctx, bo.ID, ana.ID); err != nil || !f.Accepted {
		t.Errorf("friendship = %+v, %v", f, err)
	}
	isKind(t, "deleted at kipitid", s.People(idp).DeleteUser(ctx, "sub-ana"), nil)
	if _, err := s.GetFriendship(ctx, bo.ID, ana.ID); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("after the deletion: %v", err)
	}
}

// A database synced before kipitchat kept friendships takes a snapshot next, which brings them; its cursor still says
// it holds kipitid's people.
func TestFriendshipsMigrationResyncs(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "k.db")
	before := fstest.MapFS{}
	entries, _ := fs.ReadDir(migrations, "migrations")
	for _, e := range entries[:5] {
		b, _ := fs.ReadFile(migrations, "migrations/"+e.Name())
		before[e.Name()] = &fstest.MapFile{Data: b}
	}
	db, err := openDB(ctx, path, before)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES ('kipitid_cursor', '{"Epoch":"e1","Seq":42}')`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if c, err := s.People(idp).Cursor(ctx); err != nil || c.Epoch != "" || c == (client.Cursor{}) {
		t.Errorf("cursor = %+v, %v", c, err)
	}
}
