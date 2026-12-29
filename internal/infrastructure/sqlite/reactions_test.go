package sqlite

import (
	"context"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// react has by react to the message with 👍.
func react(t *testing.T, s *Store, channel, id, by string) {
	t.Helper()
	if added, err := s.AddReaction(context.Background(), channel, id, by, "👍", 100); err != nil || !added {
		t.Fatalf("react: %v, %v", added, err)
	}
}

func TestReactions(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo, cy := newUser(t, s, "Ana"), newUser(t, s, "Bo"), newUser(t, s, "Cy")
	club := newCommunity(t, s, ana)
	gen := general(t, s, club)
	member(t, s, club, ana, bo)
	id := post(t, s, gen, ana, "hi", "")
	if m, _ := s.Message(ctx, ana, gen, id); len(m.Reactions) != 0 {
		t.Errorf("none yet: %+v", m.Reactions)
	}
	react(t, s, gen, id, bo)
	if added, err := s.AddReaction(ctx, gen, id, bo, "👍", 100); added || err != nil {
		t.Errorf("twice: %v, %v", added, err)
	}
	react(t, s, gen, id, ana)
	want := []domain.Reaction{{Emoji: "👍", UserID: bo, Name: "Bo"}, {Emoji: "👍", UserID: ana, Name: "Ana"}}
	ms, err := s.Messages(ctx, ana, gen, "", "", 50)
	if err != nil || len(ms) != 1 || len(ms[0].Reactions) != 2 || ms[0].Reactions[0] != want[0] || ms[0].Reactions[1] != want[1] {
		t.Errorf("reactions = %+v, %v", ms, err)
	}
	_, err = s.AddReaction(ctx, gen, id, bo, "🎉", 2)
	isKind(t, "one too many", err, domain.ErrConflict)
	if added, err := s.AddReaction(ctx, gen, id, bo, "👍", 2); added || err != nil {
		t.Errorf("one there already, full: %v, %v", added, err)
	}
	_, err = s.AddReaction(ctx, gen, id, cy, "👍", 100)
	isKind(t, "not a member", err, domain.ErrNotFound)
	_, err = s.AddReaction(ctx, general(t, s, newCommunity(t, s, ana)), id, ana, "🎉", 100)
	isKind(t, "another channel", err, domain.ErrNotFound)

	for i, want := range []bool{true, false} {
		if removed, err := s.RemoveReaction(ctx, gen, id, bo, "👍"); removed != want || err != nil {
			t.Errorf("take back %d: %v, %v", i, removed, err)
		}
	}
	isKind(t, "delete", del(s, gen, id, ana), nil)
	_, err = s.AddReaction(ctx, gen, id, bo, "👍", 100)
	isKind(t, "a deleted message", err, domain.ErrNotFound)

	_ = s.Close()
	if _, err := s.AddReaction(ctx, gen, id, bo, "👍", 100); err == nil {
		t.Error("add: no error")
	}
	if _, err := s.RemoveReaction(ctx, gen, id, bo, "👍"); err == nil {
		t.Error("remove: no error")
	}
}

// Whatever takes a message away takes everyone's reactions to it.
func TestReactionsGo(t *testing.T) {
	ctx := context.Background()
	for name, del := range map[string]func(s *Store, club, gen, ana, id string) error{
		"message":    func(s *Store, _, gen, ana, id string) error { return del(s, gen, id, ana) },
		"channel":    func(s *Store, _, gen, _, _ string) error { return s.DeleteChannel(ctx, gen) },
		"community":  func(s *Store, club, _, _, _ string) error { return s.DeleteCommunity(ctx, club) },
		"account":    func(s *Store, _, _, ana, _ string) error { return s.DeleteUser(ctx, ana) },
		"at kipitid": func(s *Store, _, _, _, _ string) error { return s.People(idp).DeleteUser(ctx, "sub-ana") },
		"leaving":    func(s *Store, _, _, ana, _ string) error { return s.LeaveUser(ctx, ana) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
			_, err := s.LinkIdentity(ctx, accounts.ExternalIdentity{UserID: ana, Issuer: idp, Subject: "sub-ana"})
			isKind(t, "link", err, nil)
			club := newCommunity(t, s, bo)
			gen := general(t, s, club)
			member(t, s, club, bo, ana)
			id := post(t, s, gen, ana, "plum", "")
			react(t, s, gen, id, bo)
			isKind(t, name, del(s, club, gen, ana, id), nil)
			if n := count(t, s, "reactions", "1"); n != 0 {
				t.Errorf("%d left", n)
			}
		})
	}
}
