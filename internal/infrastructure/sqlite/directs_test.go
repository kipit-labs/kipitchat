package sqlite

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

// open opens a's conversation with friend b and returns its channel.
func open(t *testing.T, s *Store, a, b string) string {
	t.Helper()
	d, err := s.OpenDirect(context.Background(), ids.New(), a, b)
	if err != nil {
		t.Fatal(err)
	}
	return d.ChannelID
}

func write(t *testing.T, s *Store, channel, author, body string) string {
	t.Helper()
	id := ids.New()
	if _, err := s.CreateMessage(context.Background(), domain.Message{ID: id, ChannelID: channel, AuthorID: author, Nonce: id, Body: body}, nil); err != nil {
		t.Fatal(err)
	}
	return id
}

// with are the people of a's list, in order; "name!" for one who is no friend.
func with(t *testing.T, s *Store, a string) (out []string) {
	t.Helper()
	ds, err := s.Directs(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		n := d.Name
		if !d.Friends {
			n += "!"
		}
		out = append(out, n)
	}
	return out
}

func TestDirects(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo, cy, dan := newUser(t, s, "ana"), newUser(t, s, "bo"), newUser(t, s, "cy"), newUser(t, s, "dan")
	befriend(t, s, ana, bo, true)
	befriend(t, s, cy, ana, true)
	befriend(t, s, dan, ana, false)

	for _, other := range []string{dan, ana, "nobody"} { // only asked, yourself, no one
		if _, err := s.OpenDirect(ctx, ids.New(), ana, other); !domain.IsKind(err, domain.ErrNotFound) {
			t.Errorf("open with %s: %v", other, err)
		}
	}
	ch := open(t, s, ana, cy)
	if again := open(t, s, cy, ana); again != ch {
		t.Errorf("one conversation per pair: %s, %s", ch, again)
	}
	if got := with(t, s, ana); !slices.Equal(got, []string{"bo", "cy"}) {
		t.Errorf("ana's, nothing said = %v", got)
	}
	write(t, s, ch, cy, "hi")
	if got := with(t, s, ana); !slices.Equal(got, []string{"cy", "bo"}) {
		t.Errorf("ana's = %v", got)
	}
	if d, err := s.Direct(ctx, ana, ch); err != nil || d.UserID != cy || !d.Friends || !d.Joined {
		t.Errorf("ana sees %+v, %v", d, err)
	}
	for _, who := range []string{bo, "nobody"} {
		if _, err := s.Direct(ctx, who, ch); !domain.IsKind(err, domain.ErrNotFound) {
			t.Errorf("%s: %v", who, err)
		}
	}
	if _, err := s.Direct(ctx, ana, ""); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("no channel: %v", err)
	}
	if got, err := s.RoomIDs(ctx, ch); err != nil || len(got) != 2 || !slices.Contains(got, ana) || !slices.Contains(got, cy) {
		t.Errorf("who is in it = %v, %v", got, err)
	}

	isKind(t, "unfriend", s.DeleteFriendship(ctx, ana, cy), nil)
	if got := with(t, s, ana); !slices.Equal(got, []string{"cy!", "bo"}) {
		t.Errorf("ana's, unfriended = %v", got)
	}
}

// Every message of the other's counts, until read, deleted ones aside; your own read the conversation.
func TestDirectUnreads(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newUser(t, s, "ana"), newUser(t, s, "bo")
	befriend(t, s, ana, bo, true)
	ch := open(t, s, ana, bo)
	unread := func(who string, mentions int) {
		t.Helper()
		us, err := s.Unreads(ctx, who)
		if err != nil || len(us) != 1 || us[0].ChannelID != ch || us[0].CommunityID != "" || us[0].Mentions != mentions || us[0].Unread != (mentions > 0) {
			t.Errorf("unreads = %+v, %v, want %d", us, err, mentions)
		}
	}
	first := write(t, s, ch, bo, "one")
	second := write(t, s, ch, bo, "two")
	unread(ana, 2)
	unread(bo, 0)
	if _, err := s.DeleteMessage(ctx, ch, second, ana); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("ana deletes bo's: %v", err)
	}
	if _, err := s.DeleteMessage(ctx, ch, second, bo); err != nil {
		t.Fatal(err)
	}
	unread(ana, 1)
	isKind(t, "read", s.MarkRead(ctx, ana, ch, first), nil)
	unread(ana, 0)
	cy := newUser(t, s, "cy")
	isKind(t, "another reads", s.MarkRead(ctx, cy, ch, first), domain.ErrNotFound)
	isKind(t, "another mutes", s.SetChannelNotify(ctx, cy, ch, domain.NotifyNone), domain.ErrNotFound)
	isKind(t, "mute", s.SetChannelNotify(ctx, ana, ch, domain.NotifyNone), nil)
}

// An account going leaves the other what they wrote; with both gone the conversation goes.
func TestDirectsOutliveAccounts(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := linked(t, s, "ana@example.com", "ana", "sub-ana").ID, linked(t, s, "bo@example.com", "bo", "sub-bo").ID
	befriend(t, s, ana, bo, true)
	ch := open(t, s, ana, bo)
	write(t, s, ch, ana, "from ana")
	mine := write(t, s, ch, bo, "from bo")

	// Leaving keeps the conversation, its own messages emptied.
	isKind(t, "ana leaves", s.LeaveUser(ctx, ana), nil)
	if d, err := s.Direct(ctx, bo, ch); err != nil || d.UserID != ana || d.Joined || !d.Friends {
		t.Errorf("bo sees %+v, %v", d, err)
	}
	if again := open(t, s, bo, ana); again != ch {
		t.Errorf("another conversation: %s", again)
	}

	// Linking an account of one's own takes it over.
	own := newUser(t, s, "own")
	isKind(t, "link", s.HandOver(ctx, accounts.ExternalIdentity{UserID: own, Issuer: idp, Subject: "sub-ana"}), nil)
	if d, err := s.Direct(ctx, bo, ch); err != nil || d.UserID != own || !d.Joined {
		t.Errorf("bo sees, linked, %+v, %v", d, err)
	}

	isKind(t, "deleted at kipitid", s.People(idp).DeleteUser(ctx, "sub-ana"), nil)
	if d, err := s.Direct(ctx, bo, ch); err != nil || d.UserID != "" || d.Name != "" || d.Friends {
		t.Errorf("bo sees, gone, %+v, %v", d, err)
	}
	if ms, err := s.Messages(ctx, bo, ch, "", "", 50); err != nil || len(ms) != 1 || ms[0].ID != mine {
		t.Errorf("messages = %+v, %v", ms, err)
	}
	isKind(t, "bo too", s.People(idp).DeleteUser(ctx, "sub-bo"), nil)
	if n, err := s.db.NewSelect().Model((*channelRow)(nil)).Where("id = ?", ch).Count(ctx); err != nil || n != 0 {
		t.Errorf("the channel: %d, %v", n, err)
	}
}

// A person of kipitid's who never signed in here is a friend to write to, not joined yet.
func TestDirectNotJoined(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana := newUser(t, s, "ana")
	isKind(t, "sync", s.People(idp).UpsertUser(ctx, client.User{Subject: "sub-bo", Name: "bo"}), nil)
	bo, _ := bySubject(s, "sub-bo")
	befriend(t, s, ana, bo.ID, true)
	if ds, err := s.Directs(ctx, ana); err != nil || len(ds) != 1 || ds[0].Joined || ds[0].ChannelID != "" || ds[0].UserID != bo.ID {
		t.Errorf("directs = %+v, %v", ds, err)
	}
}

// An account linked to the very person it is friends with and writes to has no one else there: it is never its own
// friend, and keeps what it wrote.
func TestDirectHandedOverToItsOther(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, own := linked(t, s, "ana@example.com", "ana", "sub-ana").ID, newUser(t, s, "own")
	isKind(t, "ana leaves", s.LeaveUser(ctx, ana), nil)
	befriend(t, s, ana, own, true)
	ch := open(t, s, own, ana)
	write(t, s, ch, own, "hi")
	isKind(t, "link", s.HandOver(ctx, accounts.ExternalIdentity{UserID: own, Issuer: idp, Subject: "sub-ana"}), nil)
	if ds, err := s.Directs(ctx, own); err != nil || len(ds) != 1 || ds[0].ChannelID != ch || ds[0].UserID != "" || ds[0].Friends {
		t.Errorf("own's = %+v, %v", ds, err)
	}
}

// A database that fails says so: never an empty list, nor "not found", which the app would take for the truth.
func TestDirectsStoreFails(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newUser(t, s, "ana"), newUser(t, s, "bo")
	befriend(t, s, ana, bo, true)
	ch := open(t, s, ana, bo)
	msg := write(t, s, ch, bo, "hi")
	_ = s.Close()
	_, list := s.Directs(ctx, ana)
	_, one := s.Direct(ctx, ana, ch)
	_, opened := s.OpenDirect(ctx, ids.New(), ana, bo)
	_, unread := s.Unreads(ctx, ana)
	_, room := s.RoomIDs(ctx, ch)
	_, messages := s.Messages(ctx, ana, ch, "", "", 50)
	for what, err := range map[string]error{"list": list, "one": one, "open": opened, "unreads": unread, "room": room, "messages": messages,
		"read": s.MarkRead(ctx, ana, ch, msg), "mute": s.SetChannelNotify(ctx, ana, ch, domain.NotifyNone)} {
		if err == nil || domain.IsKind(err, domain.ErrNotFound) {
			t.Errorf("%s: %v", what, err)
		}
	}
}

// Who is in a channel is asked at each write and push: never by reading every membership.
func TestChannelMembersUseIndexes(t *testing.T) {
	s := newStore(t)
	for name, q := range map[string]string{"member": "SELECT " + memberOfChannel, "read": markRead, "unreads": unreads, "push": pushTargets, "call": callTargets,
		"room": roomIDs, "channels": "SELECT ch.id FROM channels AS ch WHERE ch.community_id = ? AND " + channelsOf} {
		var steps []struct {
			ID, Parent, Notused int
			Detail              string
		}
		if err := s.db.NewRaw("EXPLAIN QUERY PLAN "+q, slices.Repeat([]any{"x"}, strings.Count(q, "?"))...).Scan(context.Background(), &steps); err != nil {
			t.Fatal(err)
		}
		if len(steps) == 0 {
			t.Errorf("%s: no plan", name)
		}
		for _, step := range steps {
			// The view's own rows (a, mb) are those of the channel or the person by then.
			if strings.HasPrefix(step.Detail, "SCAN") && !slices.Contains([]string{"SCAN CONSTANT ROW", "SCAN a", "SCAN mb"}, step.Detail) {
				t.Errorf("%s: %s", name, step.Detail)
			}
		}
	}
}

// A missed call is unread for the one called, puts the conversation first, pushes as a message and says so in the replies
// to it; its caller has read it, but not what the other wrote meanwhile. Deleted, or its caller gone, nothing is left of it.
func TestMissedCalls(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo, cy := newUser(t, s, "Ana"), newUser(t, s, "Bo"), newUser(t, s, "Cy")
	befriend(t, s, ana, bo, true)
	befriend(t, s, bo, cy, true)
	dm := open(t, s, ana, bo)
	write(t, s, open(t, s, bo, cy), cy, "hi")
	miss := func() string {
		t.Helper()
		id := ids.New()
		isKind(t, "missed", create(s, domain.Message{ID: id, ChannelID: dm, AuthorID: ana, Nonce: id, MissedCall: true}), nil)
		return id
	}
	unread := func(what, who string, want bool, n int) {
		t.Helper()
		if u := unreadOf(t, s, who, dm); u.Unread != want || u.Mentions != n {
			t.Errorf("%s: %+v, want unread %v, %d", what, u, want, n)
		}
	}
	session(t, s, "sess-bo", bo, "", time.Now())
	subscribe(t, s, bo, "sess-bo", "https://push/bo")

	first := miss()
	if m, err := s.Message(ctx, bo, dm, first); err != nil || !m.MissedCall || m.Body != "" {
		t.Fatalf("missed = %+v, %v", m, err)
	}
	unread("called", bo, true, 1)
	unread("the caller", ana, false, 0)
	if got := with(t, s, bo); !slices.Equal(got, []string{"Ana", "Cy"}) {
		t.Errorf("bo's conversations: %v", got)
	}
	if ts, err := s.PushTargets(ctx, first, false); err != nil || len(ts) != 1 || !ts[0].MissedCall || ts[0].Call || ts[0].Body != "" {
		t.Errorf("pushes %+v, %v", ts, err)
	}
	reply := post(t, s, dm, bo, "I was out", first)
	if m, _ := s.Message(ctx, ana, dm, reply); m.ReplyTo == nil || !m.ReplyTo.MissedCall || m.MissedCall {
		t.Errorf("reply = %+v", m)
	}
	second := miss()
	unread("called again", bo, true, 1)
	unread("the caller, with bo's reply not read", ana, true, 1)
	isKind(t, "read", s.MarkRead(ctx, ana, dm, second), nil)
	unread("the caller, once read", ana, false, 0)

	isKind(t, "silence", s.SetChannelNotify(ctx, bo, dm, domain.NotifyNone), nil)
	if ts, err := s.PushTargets(ctx, second, false); err != nil || len(ts) != 0 {
		t.Errorf("silenced, pushes %+v, %v", ts, err)
	}
	unread("silenced", bo, true, 1)
	isKind(t, "delete", del(s, dm, second, ana), nil)
	unread("deleted", bo, false, 0)
	gone := func(what, id string) {
		t.Helper()
		if m, err := s.Message(ctx, bo, dm, id); err != nil || m.MissedCall || m.DeletedAt == nil {
			t.Errorf("%s = %+v, %v", what, m, err)
		}
	}
	gone("deleted", second)
	third := miss()
	isKind(t, "the caller goes", s.DeleteUser(ctx, ana), nil)
	unread("caller gone", bo, false, 0)
	gone("caller gone", third)
	isKind(t, "a call of an account gone", create(s, domain.Message{ID: ids.New(), ChannelID: dm, AuthorID: ana, Nonce: "n", MissedCall: true}), domain.ErrNotFound)
}
