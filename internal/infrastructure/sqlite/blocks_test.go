package sqlite

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

func block(t *testing.T, s *Store, blocker, blocked string) {
	t.Helper()
	isKind(t, "block", s.CreateBlock(context.Background(), social.Block{BlockerID: blocker, BlockedID: blocked, CreatedAt: time.Now()}), nil)
}

// Who blocked gets no unread mark, mention nor push from the other in a community, from before the block or after it;
// the other gets theirs as before. Unblocking brings back what was unread, not the mentions kept back.
func TestBlockedMessages(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo, cy := newUser(t, s, "Ana"), newUser(t, s, "Bo"), newUser(t, s, "Cy")
	club := newCommunity(t, s, ana)
	gen := general(t, s, club)
	member(t, s, club, ana, bo)
	member(t, s, club, ana, cy)
	for _, u := range []string{ana, bo} {
		session(t, s, "s-"+u, u, "", time.Now())
		subscribe(t, s, u, "s-"+u, "https://push/"+u)
		isKind(t, "all", s.SetCommunityNotify(ctx, club, u, domain.NotifyAll), nil)
	}
	says := func(author string, mentions ...string) (id string, got []string) {
		t.Helper()
		m := domain.Message{ID: ids.New(), ChannelID: gen, AuthorID: author, Nonce: ids.New(), Body: "hi"}
		got, err := s.CreateMessage(ctx, m, mentions)
		isKind(t, "say", err, nil)
		return m.ID, got
	}
	before, _ := says(bo, ana)
	if u := unreadOf(t, s, ana, gen); !u.Unread || u.Mentions != 1 {
		t.Fatalf("before the block: %+v", u)
	}
	block(t, s, ana, bo)
	if u := unreadOf(t, s, ana, gen); u.Unread || u.Mentions != 0 {
		t.Errorf("blocked: %+v", u)
	}
	if got := endpoints(t, s, before); len(got) != 0 {
		t.Errorf("a push on its way: %v", got)
	}
	after, got := says(bo, ana, cy)
	if !slices.Equal(got, []string{cy}) || len(endpoints(t, s, after)) != 0 {
		t.Errorf("mentions %v, pushes to %v", got, endpoints(t, s, after))
	}
	theirs, got := says(ana, bo)
	if u := unreadOf(t, s, bo, gen); !slices.Equal(got, []string{bo}) || !slices.Equal(endpoints(t, s, theirs), []string{"https://push/" + bo}) || !u.Unread || u.Mentions != 1 {
		t.Errorf("the one blocked: mentions %v, %+v", got, u)
	}
	says(cy)
	if u := unreadOf(t, s, ana, gen); !u.Unread || u.Mentions != 0 {
		t.Errorf("someone else's: %+v", u)
	}
	isKind(t, "unblock", s.DeleteBlock(ctx, ana, bo), nil)
	if u := unreadOf(t, s, ana, gen); !u.Unread || u.Mentions != 0 {
		t.Errorf("unblocked: %+v", u)
	}
}

// In a private conversation, what was unread of someone blocked no longer counts, and a call on its way pushes to
// neither.
func TestBlockedDirect(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
	befriend(t, s, ana, bo, true)
	d := open(t, s, ana, bo)
	for _, u := range []string{ana, bo} {
		session(t, s, "s-"+u, u, "", time.Now())
		subscribe(t, s, u, "s-"+u, "https://push/"+u)
	}
	write(t, s, d, bo, "hi")
	block(t, s, ana, bo)
	if u := unreadOf(t, s, ana, d); u.Unread || u.Mentions != 0 {
		t.Errorf("ana's = %+v", u)
	}
	for _, caller := range []string{ana, bo} {
		if ts, err := s.CallTargets(ctx, d, caller, false); err != nil || len(ts) != 0 {
			t.Errorf("a call pushes to %+v, %v", ts, err)
		}
	}
	for _, u := range []string{ana, bo} {
		if x, err := s.Direct(ctx, u, d); err != nil || x.Friends || x.Name == "" {
			t.Errorf("the conversation = %+v, %v", x, err)
		}
	}
}

// A block again leaves the request the person blocked sent since.
func TestBlockAgain(t *testing.T) {
	s := newStore(t)
	ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
	block(t, s, ana, bo)
	befriend(t, s, bo, ana, false)
	block(t, s, ana, bo)
	if _, err := s.GetFriendship(context.Background(), ana, bo); err != nil {
		t.Errorf("bo's request: %v", err)
	}
}

// A link moves the blocks, picture and avatar id of the person the sync made onto the account, both ways round; a block ends the
// friendship it meets there, a request of the blocked person's stays.
func TestHandOverBlocks(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	if err := s.People(idp).UpsertUser(ctx, client.User{Subject: "sub-ana", Name: "Ana", Picture: "v1"}); err != nil {
		t.Fatal(err)
	}
	person, _ := bySubject(s, "sub-ana")
	ana, bo, cy, di, eve := newUser(t, s, "ana"), newUser(t, s, "bo"), newUser(t, s, "cy"), newUser(t, s, "di"), newUser(t, s, "eve")
	block(t, s, person.ID, bo)
	block(t, s, cy, person.ID)
	block(t, s, person.ID, ana) // itself, once linked
	befriend(t, s, ana, bo, true)
	befriend(t, s, ana, cy, false)
	block(t, s, ana, di)
	befriend(t, s, person.ID, di, true)
	befriend(t, s, ana, eve, true)
	isKind(t, "link", s.HandOver(ctx, accounts.ExternalIdentity{UserID: ana, Issuer: idp, Subject: "sub-ana"}), nil)
	for _, c := range []struct {
		other        string
		mine, theirs bool
		friendship   error
	}{{bo, true, false, domain.ErrNotFound}, {cy, false, true, nil}, {di, true, false, domain.ErrNotFound}, {eve, false, false, nil}} {
		mine, theirs, err := s.BlocksBetween(ctx, ana, c.other)
		if err != nil || mine != c.mine || theirs != c.theirs {
			t.Errorf("%s: %v, %v, %v", c.other, mine, theirs, err)
		}
		_, err = s.GetFriendship(ctx, ana, c.other)
		isKind(t, "friendship", err, c.friendship)
	}
	if u, err := s.GetUser(ctx, ana); err != nil || u.Picture != "v1" || u.AvatarID != "sub-ana" {
		t.Errorf("ana = %+v, %v", u, err)
	}
	if n := count(t, s, "blocks", "blocker_id = blocked_id"); n != 0 {
		t.Error("she blocked herself")
	}
}

// Leaving kipitchat keeps the blocks, picture and avatar id, kipitid's; leaving kipitid keeps the blocks alone.
func TestLeaveKeepsBlocks(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := linked(t, s, "ana@example.com", "Ana", "sub-ana"), linked(t, s, "bo@example.com", "Bo", "sub-bo")
	isKind(t, "picture", s.People(idp).UpsertUser(ctx, client.User{Subject: "sub-ana", Name: "Ana", Picture: "v1"}), nil)
	block(t, s, ana.ID, bo.ID)
	block(t, s, bo.ID, ana.ID)
	kept := func(picture, avatarID string) {
		t.Helper()
		if ab, ba, err := s.BlocksBetween(ctx, ana.ID, bo.ID); err != nil || !ab || !ba {
			t.Errorf("blocks: %v, %v, %v", ab, ba, err)
		}
		if ps, err := s.ListBlocks(ctx, bo.ID); err != nil || len(ps) != 1 || ps[0].Picture != picture || ps[0].AvatarID != avatarID {
			t.Errorf("bo's = %+v, %v", ps, err)
		}
	}
	isKind(t, "leave", s.LeaveUser(ctx, ana.ID), nil)
	kept("v1", "sub-ana")
	isKind(t, "leave kipitid", s.Leave(ctx, idp, bo.ID), nil)
	kept("", "")
	isKind(t, "a sync since", SyncedFriendships{s}.CreateBlock(ctx, social.Block{BlockerID: ana.ID, BlockedID: bo.ID}), accounts.ErrLeftKipitid)
	isKind(t, "a sync since", SyncedFriendships{s}.DeleteBlock(ctx, ana.ID, bo.ID), accounts.ErrLeftKipitid)
	kept("", "")
}
