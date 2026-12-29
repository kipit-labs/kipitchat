package sqlite

import (
	"context"
	"slices"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

// Every read and write of a private channel, by who asks: its owner, an admin and who was added are in it; a member
// kept out, and someone taken out, demoted or gone from the community, are told nothing of it.
func TestPrivateChannel(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo, cy, dy := newUser(t, s, "Ana"), newUser(t, s, "Bo"), newUser(t, s, "Cy"), newUser(t, s, "Dy")
	club := newCommunity(t, s, ana)
	for _, u := range []string{bo, cy, dy} {
		member(t, s, club, ana, u)
	}
	isKind(t, "bo an admin", s.SetRole(ctx, club, bo, domain.RoleAdmin, ana), nil)
	den, err := s.CreateChannel(ctx, domain.Channel{ID: ids.New(), CommunityID: club, Kind: domain.ChannelText, Name: "den", Private: true}, ana)
	isKind(t, "create", err, nil)
	last, err := s.CreateChannel(ctx, domain.Channel{ID: ids.New(), CommunityID: club, Kind: domain.ChannelText, Name: "last"}, ana)
	isKind(t, "create", err, nil)
	isKind(t, "add cy", s.AddToChannel(ctx, den.ID, cy, ana), nil)
	isKind(t, "add cy again", s.AddToChannel(ctx, den.ID, cy, ana), nil)
	isKind(t, "add no member", s.AddToChannel(ctx, den.ID, newUser(t, s, "Out"), ana), domain.ErrNotFound)
	isKind(t, "add to a public channel", s.AddToChannel(ctx, last.ID, cy, ana), domain.ErrNotFound)
	said := post(t, s, den.ID, ana, "secret plan", "")

	in := func(who string, want bool) {
		t.Helper()
		kind := domain.ErrNotFound
		if want {
			kind = nil
		}
		_, err := s.Channel(ctx, who, den.ID)
		isKind(t, "channel", err, kind)
		_, err = s.Message(ctx, who, den.ID, said)
		isKind(t, "message", err, kind)
		isKind(t, "read", s.MarkRead(ctx, who, den.ID, said), kind)
		isKind(t, "notify", s.SetChannelNotify(ctx, who, den.ID, domain.NotifyAll), kind)
		isKind(t, "send", create(s, domain.Message{ID: ids.New(), ChannelID: den.ID, AuthorID: who, Nonce: ids.New(), Body: "x"}), kind)
		if added, err := s.AddReaction(ctx, den.ID, said, who, ids.New(), 100); added != want {
			t.Errorf("react: %v, %v", added, err)
		}
		ms, err := s.Messages(ctx, who, den.ID, "", "", 50)
		if err != nil || (len(ms) > 0) != want {
			t.Errorf("messages = %d, %v", len(ms), err)
		}
		found, err := s.SearchMessages(ctx, who, club, "secret", "", 50)
		if err != nil || (len(found) > 0) != want {
			t.Errorf("search = %d, %v", len(found), err)
		}
		us, err := s.Unreads(ctx, who)
		if err != nil || slices.ContainsFunc(us, func(u domain.Unread) bool { return u.ChannelID == den.ID }) != want {
			t.Errorf("unreads = %+v, %v", us, err)
		}
		room, err := s.RoomIDs(ctx, den.ID)
		if err != nil || slices.Contains(room, who) != want {
			t.Errorf("room = %v, %v", room, err)
		}
		people, err := s.ChannelMembers(ctx, den.ID)
		if err != nil || slices.ContainsFunc(people, func(m domain.Member) bool { return m.UserID == who }) != want {
			t.Errorf("members = %+v, %v", people, err)
		}
		// A gap in the positions would tell of the channel.
		chs, err := s.Channels(ctx, who, club)
		if err != nil || slices.ContainsFunc(chs, func(c domain.Channel) bool { return c.ID == den.ID }) != want || len(chs) == 0 {
			t.Fatalf("channels = %+v, %v", chs, err)
		}
		for i, c := range chs {
			if c.Position != i {
				t.Errorf("position %d at %d", c.Position, i)
			}
		}
	}
	mentioned := func(who string) string {
		t.Helper()
		id := ids.New()
		got, err := s.CreateMessage(ctx, domain.Message{ID: id, ChannelID: den.ID, AuthorID: ana, Nonce: id, Body: "@all"}, []string{who, dy})
		if err != nil || !slices.Equal(got, []string{who}) {
			t.Fatalf("mentioned %v, %v", got, err)
		}
		return id
	}
	in(ana, true)
	in(bo, true)
	in(cy, true)
	in(dy, false)

	// Out: an edit of what mentioned them has no one to tell.
	byCy, byBo := mentioned(cy), mentioned(bo)
	isKind(t, "take cy out", s.RemoveFromChannel(ctx, den.ID, cy, ana), nil)
	isKind(t, "take cy out again", s.RemoveFromChannel(ctx, den.ID, cy, ana), domain.ErrNotFound)
	isKind(t, "bo no longer an admin", s.SetRole(ctx, club, bo, domain.RoleMember, ana), nil)
	in(cy, false)
	in(bo, false)
	for _, m := range []string{byCy, byBo} {
		if _, gone, err := s.EditMessage(ctx, den.ID, m, ana, "nobody", nil); err != nil || len(gone) != 0 {
			t.Errorf("unmentioned %v, %v", gone, err)
		}
	}
	for _, table := range channelRows {
		var n int
		if err := s.db.NewRaw("SELECT count(*) FROM "+table+" WHERE channel_id = ? AND user_id IN (?, ?)", den.ID, bo, cy).Scan(ctx, &n); err != nil || n != 0 {
			t.Errorf("%d %s left, %v", n, table, err)
		}
	}

	// Back in a community, not in its private channels.
	isKind(t, "add cy", s.AddToChannel(ctx, den.ID, cy, ana), nil)
	in(cy, true)
	isKind(t, "cy leaves", s.RemoveMember(ctx, club, cy, cy), nil)
	member(t, s, club, ana, cy)
	in(cy, false)
	isKind(t, "add dy", s.AddToChannel(ctx, den.ID, dy, ana), nil)
	isKind(t, "dy's account goes", s.DeleteUser(ctx, dy), nil)
	isKind(t, "delete", s.DeleteChannel(ctx, den.ID, ana), nil)
}
