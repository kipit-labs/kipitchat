package sqlite

import (
	"context"
	"sync"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

// unreadOf is user's unread in channel, which must be one of their channels.
func unreadOf(t *testing.T, s *Store, user, channel string) domain.Unread {
	t.Helper()
	u, err := s.Unread(context.Background(), user, channel)
	isKind(t, "unread", err, nil)
	return u
}

// A channel is unread once a message not deleted comes after the last one read; its mentions after it count. Reading
// only moves forward, by members, to a message of the channel; one's own message is read.
func TestReadStates(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo, out := newUser(t, s, "Ana"), newUser(t, s, "Bo"), newUser(t, s, "Out")
	club, other := newCommunity(t, s, ana), newCommunity(t, s, out)
	gen, away := general(t, s, club), general(t, s, other)
	member(t, s, club, ana, bo)
	_, err := s.CreateChannel(ctx, domain.Channel{ID: ids.New(), CommunityID: club, Kind: domain.ChannelVoice, Name: "talk"}, ana)
	isKind(t, "voice", err, nil)
	news, err := s.CreateChannel(ctx, domain.Channel{ID: ids.New(), CommunityID: club, Kind: domain.ChannelText, Name: "news"}, ana)
	isKind(t, "news", err, nil)

	if u := unreadOf(t, s, bo, gen); u.Unread || u.Mentions != 0 || u.LastReadID != "" || u.CommunityID != club {
		t.Fatalf("empty channel: %+v", u)
	}
	first := post(t, s, gen, ana, "hi", "")
	if u := unreadOf(t, s, ana, gen); u.Unread || u.LastReadID != first {
		t.Errorf("her own message: %+v", u)
	}
	m := domain.Message{ID: ids.New(), ChannelID: gen, AuthorID: ana, Nonce: ids.New(), Body: "@Bo"}
	_, err = s.CreateMessage(ctx, m, []string{bo})
	isKind(t, "mention", err, nil)
	if u := unreadOf(t, s, bo, gen); !u.Unread || u.Mentions != 1 {
		t.Errorf("for Bo: %+v", u)
	}

	all, err := s.Unreads(ctx, bo)
	if err != nil || len(all) != 2 || all[0].ChannelID != gen || all[1].ChannelID != news.ID {
		t.Fatalf("Bo's unreads = %+v, %v", all, err)
	}

	isKind(t, "read the first", s.MarkRead(ctx, bo, gen, first), nil)
	if u := unreadOf(t, s, bo, gen); !u.Unread || u.Mentions != 1 || u.LastReadID != first {
		t.Errorf("read up to the first: %+v", u)
	}
	isKind(t, "read all", s.MarkRead(ctx, bo, gen, m.ID), nil)
	isKind(t, "back", s.MarkRead(ctx, bo, gen, first), nil)
	if u := unreadOf(t, s, bo, gen); u.Unread || u.Mentions != 0 || u.LastReadID != m.ID {
		t.Errorf("read all, then back: %+v", u)
	}
	later := post(t, s, gen, ana, "later", "")
	isKind(t, "delete", del(s, gen, later, ana), nil)
	if u := unreadOf(t, s, bo, gen); u.Unread {
		t.Errorf("a deleted message is unread: %+v", u)
	}

	elsewhere := post(t, s, away, out, "away", "")
	for what, c := range map[string][3]string{
		"a message of another channel": {bo, gen, elsewhere},
		"under another channel":        {bo, news.ID, first},
		"no such message":              {bo, gen, "nope"},
		"an outsider":                  {out, gen, first},
		"a channel not theirs":         {bo, away, elsewhere},
	} {
		isKind(t, what, s.MarkRead(ctx, c[0], c[1], c[2]), domain.ErrNotFound)
	}
	_, err = s.Unread(ctx, out, gen)
	isKind(t, "an outsider's unread", err, domain.ErrNotFound)
}

// Reads racing each other end on the newest; a read or a mention racing a kick leaves nothing of the person in the
// community, whichever lands first: the membership is checked in the write, and the kick forgets in its own.
func TestReadRaces(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
	club := newCommunity(t, s, ana)
	gen := general(t, s, club)
	member(t, s, club, ana, bo)
	var posted []string
	for range 20 {
		posted = append(posted, post(t, s, gen, ana, "hi", ""))
	}
	var wg sync.WaitGroup
	for _, id := range posted {
		wg.Go(func() { _ = s.MarkRead(ctx, bo, gen, id) })
	}
	wg.Wait()
	if u := unreadOf(t, s, bo, gen); u.LastReadID != posted[len(posted)-1] {
		t.Errorf("after racing reads: %+v", u)
	}

	for range 10 {
		wg.Go(func() { _ = s.MarkRead(ctx, bo, gen, posted[0]) })
		wg.Go(func() {
			_, _ = s.CreateMessage(ctx, domain.Message{ID: ids.New(), ChannelID: gen, AuthorID: ana, Nonce: ids.New(), Body: "@Bo"}, []string{bo})
		})
		var kick error
		wg.Go(func() { kick = s.RemoveMember(ctx, club, bo, ana) })
		wg.Wait()
		isKind(t, "kick", kick, nil)
		if n := count(t, s, "read_states", "user_id = ?", bo) + count(t, s, "mentions", "user_id = ?", bo); n != 0 {
			t.Fatalf("%d rows of Bo's left after a kick", n)
		}
		member(t, s, club, ana, bo) // back, for the next round
	}
}

// A member's level for a channel shows in its unread and goes back to the community's with ""; their level for the
// community is on their communities. Not a member, both are not found.
func TestNotifyLevels(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo, out := newUser(t, s, "Ana"), newUser(t, s, "Bo"), newUser(t, s, "Out")
	club := newCommunity(t, s, ana)
	gen := general(t, s, club)
	member(t, s, club, ana, bo)

	if cs, _ := s.Communities(ctx, bo); len(cs) != 1 || cs[0].Notify != domain.NotifyMentions {
		t.Fatalf("default: %+v", cs)
	}
	isKind(t, "community", s.SetCommunityNotify(ctx, club, bo, domain.NotifyNone), nil)
	if m, _ := s.Member(ctx, club, bo); m.Notify != domain.NotifyNone {
		t.Errorf("member = %+v", m)
	}
	isKind(t, "channel", s.SetChannelNotify(ctx, bo, gen, domain.NotifyAll), nil)
	isKind(t, "channel again", s.SetChannelNotify(ctx, bo, gen, domain.NotifyMentions), nil)
	if u := unreadOf(t, s, bo, gen); u.Notify != domain.NotifyMentions {
		t.Errorf("unread = %+v", u)
	}
	isKind(t, "follow the community", s.SetChannelNotify(ctx, bo, gen, ""), nil)
	if u := unreadOf(t, s, bo, gen); u.Notify != "" {
		t.Errorf("unread = %+v", u)
	}
	isKind(t, "an outsider's channel", s.SetChannelNotify(ctx, out, gen, domain.NotifyAll), domain.ErrNotFound)
	isKind(t, "an outsider's community", s.SetCommunityNotify(ctx, club, out, domain.NotifyAll), domain.ErrNotFound)
	isKind(t, "no channel", s.SetChannelNotify(ctx, bo, "nope", domain.NotifyAll), domain.ErrNotFound)
}
