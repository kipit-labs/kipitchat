package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// accountstest.RunKipitid is the contract of Leave, Left and Rejoin (cmd/kipitchat); these are kipitchat's own.

// Once the app left kipitid, no write of its sync gets in, friendships included, while the app's own friends work on.
func TestSyncAfterLeaving(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	ana, bo := linked(t, s, "ana@b.c", "Ana", "sub-ana"), linked(t, s, "bo@b.c", "Bo", "sub-bo")
	asked := social.Friendship{RequesterID: ana.ID, AddresseeID: bo.ID, CreatedAt: now()}
	if err := (SyncedFriendships{s}).CreateFriendship(ctx, asked); err != nil {
		t.Fatal(err)
	}
	if err := s.Leave(ctx, idp, ana.ID); err != nil {
		t.Fatal(err)
	}
	for what, err := range map[string]error{
		"UpsertUser":       p.UpsertUser(ctx, client.User{Subject: "sub-cy", Name: "Cy"}),
		"DeleteUser":       p.DeleteUser(ctx, "sub-bo"),
		"RevokeSessions":   p.RevokeSessions(ctx, "sub-bo", "", time.Now()),
		"SetCursor":        p.SetCursor(ctx, client.Cursor{Epoch: "e", Seq: 1}),
		"CreateFriendship": SyncedFriendships{s}.CreateFriendship(ctx, asked),
		"AcceptFriendship": SyncedFriendships{s}.AcceptFriendship(ctx, ana.ID, bo.ID, time.Now()),
		"DeleteFriendship": SyncedFriendships{s}.DeleteFriendship(ctx, ana.ID, bo.ID),
	} {
		if !errors.Is(err, accounts.ErrLeftKipitid) {
			t.Errorf("%s = %v", what, err)
		}
	}
	if err := s.AcceptFriendship(ctx, ana.ID, bo.ID, time.Now()); err != nil {
		t.Errorf("bo accepts ana here: %v", err)
	}
}

// Back at kipitid, an account with a password of its own keeps who it was there until it links again: that signs no
// one in, and isn't kipitid's. Deleting the account deletes it, where a linked one leaves kipitid's person.
func TestKeptIdentityIsNoLink(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	boss := linked(t, s, "boss@b.c", "Boss", "sub-boss")
	bo := linked(t, s, "bo@b.c", "Bo", "sub-bo")
	for _, err := range []error{s.Leave(ctx, idp, boss.ID), s.UpdatePassword(ctx, bo.ID, "h"), s.Rejoin(ctx, idp)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	// Bo links another provider and loses the password: the kept identity is no other way in.
	other, err := s.LinkIdentity(ctx, accounts.ExternalIdentity{UserID: bo.ID, Issuer: "https://other.example", Subject: "bo"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdatePassword(ctx, bo.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UnlinkIdentity(ctx, bo.ID, other.ID); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("unlinking the last way in: %v", err)
	}
	if err := s.UpdatePassword(ctx, bo.ID, "h"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UnlinkIdentity(ctx, bo.ID, other.ID); err != nil {
		t.Fatal(err)
	}

	owner := newUser(t, s, "owner")
	if err := s.SetGroup(ctx, owner, accounts.GroupAdmin, true); err != nil {
		t.Fatal(err)
	}
	if err := s.LeaveUser(ctx, boss.ID); err != nil { // linked: kipitid's person stays
		t.Fatal(err)
	}
	if u, err := s.GetUser(ctx, boss.ID); err != nil || u.Email != "" {
		t.Errorf("boss = %+v, %v", u, err)
	}
	if err := s.LeaveUser(ctx, bo.ID); err != nil { // not linked: deleted
		t.Fatal(err)
	}
	if _, err := s.GetUser(ctx, bo.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("bo after deleting his account: %v", err)
	}
}

// Back at kipitid, friends may write to the person its sync made beside an account not linked again yet, who has a
// conversation with them already: linking makes them one, nothing written lost.
func TestConversationsBesideMerge(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := linked(t, s, "ana@b.c", "Ana", "sub-ana").ID, linked(t, s, "bo@b.c", "Bo", "sub-bo").ID
	befriend(t, s, ana, bo, true)
	first := open(t, s, ana, bo)
	old := write(t, s, first, bo, "before")
	for _, err := range []error{s.Leave(ctx, idp, ana), s.UpdatePassword(ctx, bo, "h"), s.Rejoin(ctx, idp),
		s.People(idp).UpsertUser(ctx, client.User{Subject: "sub-bo", Name: "Bo"})} {
		if err != nil {
			t.Fatal(err)
		}
	}
	beside, err := bySubject(s, "sub-bo")
	if err != nil || beside.ID == bo {
		t.Fatalf("beside = %+v, %v", beside, err)
	}
	befriend(t, s, ana, beside.ID, true)
	second := open(t, s, ana, beside.ID)
	write(t, s, second, beside.ID, "theirs")
	shown := postPicture(t, s, second, beside.ID, "")
	since := write(t, s, second, ana, "since")
	react(t, s, second, since, beside.ID)
	isKind(t, "read", s.MarkRead(ctx, ana, second, since), nil)
	link := func() error {
		return s.HandOver(ctx, accounts.ExternalIdentity{UserID: bo, Issuer: idp, Subject: "sub-bo"})
	}
	for _, when := range []string{"DELETE ON users", "INSERT ON friendships", "UPDATE OF author_id ON messages", "UPDATE OF channel_id ON messages",
		"DELETE ON channels"} {
		failOn(t, s, "BEFORE "+when)
		if err := link(); err == nil || count(t, s, "directs", "user_a IS NOT NULL AND user_b IS NOT NULL") != 2 || count(t, s, "users", "id = ?", beside.ID) != 1 {
			t.Errorf("%s fails: %v, or half linked", when, err)
		}
		_, _ = s.db.ExecContext(ctx, "DROP TRIGGER fail")
	}
	isKind(t, "link", link(), nil)

	for _, id := range []string{ana, bo} {
		if ds, err := s.Directs(ctx, id); err != nil || len(ds) != 1 || ds[0].ChannelID != first || !ds[0].Friends || ds[0].LastMessageID != since {
			t.Errorf("conversations = %+v, %v", ds, err)
		}
	}
	if ms, err := s.Messages(ctx, ana, first, "", "", 50); err != nil || len(ms) != 4 || ms[0].ID != old && ms[3].ID != old {
		t.Errorf("messages = %+v, %v", ms, err)
	}
	if m, err := s.Message(ctx, ana, first, since); err != nil || len(m.Reactions) != 1 || m.Reactions[0].UserID != bo {
		t.Errorf("the reaction made there: %+v, %v", m.Reactions, err)
	}
	if a, b := finds(t, s, bo, first, "theirs"), finds(t, s, ana, second, "theirs"); len(a) != 1 || len(b) != 0 {
		t.Errorf("finds %q in the conversation, %q in the one merged", a, b)
	}
	if m, err := s.Message(ctx, ana, first, shown); err != nil || m.Picture == nil || len(loose(t, s)) != 0 {
		t.Errorf("the picture sent there: %+v, %v", m, err)
	}
	if u := unreadOf(t, s, ana, first); u.Unread {
		t.Errorf("ana read it all: %+v", u)
	}
	if n := count(t, s, "channels", "id = ?", second); n != 0 {
		t.Error("the other conversation is still there")
	}
}

// A database that fails says so, rather than that kipitchat left kipitid or didn't.
func TestLeaveStoreFails(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana := linked(t, s, "ana@b.c", "Ana", "sub-ana").ID
	_ = s.Close()
	_, left := s.Left(ctx)
	for what, err := range map[string]error{"left": left, "leave": s.Leave(ctx, idp, ana), "rejoin": s.Rejoin(ctx, idp),
		"sync": s.People(idp).DeleteUser(ctx, "sub-ana")} {
		if err == nil || errors.Is(err, accounts.ErrLeftKipitid) || errors.Is(err, accounts.ErrNotOnKipitid) || errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: %v", what, err)
		}
	}
}
