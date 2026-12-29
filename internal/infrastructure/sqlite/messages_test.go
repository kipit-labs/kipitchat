package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

// general is the id of the community's first channel.
func general(t *testing.T, s *Store, community string) string {
	t.Helper()
	chs, err := s.Channels(context.Background(), ownerOf(t, s, community), community)
	if err != nil || len(chs) == 0 {
		t.Fatalf("channels = %v, %v", chs, err)
	}
	return chs[0].ID
}

func ownerOf(t *testing.T, s *Store, community string) string {
	t.Helper()
	c, err := s.Community(context.Background(), community)
	if err != nil {
		t.Fatal(err)
	}
	return c.OwnerID
}

// deleteChannel has the owner of its community delete the channel.
func deleteChannel(s *Store, id string) error {
	ctx := context.Background()
	var owner string
	if err := s.db.NewRaw("SELECT owner_id FROM communities WHERE id = (SELECT community_id FROM channels WHERE id = ?)", id).Scan(ctx, &owner); err != nil {
		return err
	}
	return s.DeleteChannel(ctx, id, owner)
}

// post saves a message of author's in channel, replying to reply ("" for none), and returns its id.
func post(t *testing.T, s *Store, channel, author, body, reply string) string {
	t.Helper()
	m := domain.Message{ID: ids.New(), ChannelID: channel, AuthorID: author, Nonce: ids.New(), Body: body}
	if reply != "" {
		m.ReplyTo = &domain.Reply{ID: reply}
	}
	isKind(t, "post "+body, create(s, m), nil)
	return m.ID
}

// member makes user a member of the community.
func member(t *testing.T, s *Store, community, owner, user string) {
	t.Helper()
	_, err := s.JoinCommunity(context.Background(), invite(t, s, community, owner, domain.CommunityInvite{}), user)
	isKind(t, "join", err, nil)
}

func TestMessages(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo, cy := newUser(t, s, "Ana"), newUser(t, s, "Bo"), newUser(t, s, "Cy")
	club, other := newCommunity(t, s, ana), newCommunity(t, s, cy)
	gen, elsewhere := general(t, s, club), general(t, s, other)
	member(t, s, club, ana, bo)

	first := post(t, s, gen, ana, "hello", "")
	m, err := s.Message(ctx, ana, gen, first)
	if err != nil || m.Body != "hello" || m.AuthorName != "Ana" || m.CommunityID != club || m.ReplyTo != nil || m.CreatedAt.IsZero() {
		t.Fatalf("message = %+v, %v", m, err)
	}
	_, err = s.Message(ctx, ana, elsewhere, first)
	isKind(t, "under another channel", err, domain.ErrNotFound)

	// The nonce is the author's key: once only, and it finds the message again.
	dup := domain.Message{ID: ids.New(), ChannelID: gen, AuthorID: ana, Nonce: m.Nonce, Body: "again"}
	isKind(t, "same nonce", create(s, dup), domain.ErrConflict)
	if got, err := s.MessageByNonce(ctx, ana, gen, m.Nonce); err != nil || got.ID != first {
		t.Errorf("by nonce = %+v, %v", got, err)
	}
	_, err = s.MessageByNonce(ctx, bo, gen, m.Nonce)
	isKind(t, "someone else's nonce", err, domain.ErrNotFound)
	isKind(t, "no channel", create(s, domain.Message{ID: ids.New(), ChannelID: "nope", AuthorID: ana, Nonce: "n", Body: "x"}),
		domain.ErrNotFound)
	isKind(t, "reply to nothing", create(s, domain.Message{ID: ids.New(), ChannelID: gen, AuthorID: ana, Nonce: "n",
		Body: "x", ReplyTo: &domain.Reply{ID: "nope"}}), domain.ErrNotFound)

	reply := post(t, s, gen, bo, "hi Ana", first)
	if m, _ := s.Message(ctx, ana, gen, reply); m.ReplyTo == nil || m.ReplyTo.ID != first || m.ReplyTo.Body != "hello" ||
		m.ReplyTo.AuthorName != "Ana" || m.ReplyTo.AuthorID != ana || m.ReplyTo.Deleted {
		t.Errorf("reply = %+v", m.ReplyTo)
	}
	third := post(t, s, gen, ana, "third", "")
	post(t, s, elsewhere, cy, "not here", "")

	page := func(before, after string, limit int) []string {
		ms, err := s.Messages(ctx, ana, gen, before, after, limit)
		isKind(t, "messages", err, nil)
		var out []string
		for _, m := range ms {
			out = append(out, m.Body)
		}
		return out
	}
	for name, c := range map[string]struct {
		got  []string
		want string
	}{
		"newest":         {page("", "", 2), "hi Ana,third"},
		"before":         {page(third, "", 1), "hi Ana"},
		"after":          {page("", first, 1), "hi Ana"},
		"all":            {page("", "", 50), "hello,hi Ana,third"},
		"before the end": {page(first, "", 50), ""},
	} {
		if got := join(c.got); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}

	// Only the author edits, a member still; a deleted message isn't edited.
	isKind(t, "edit, not the author", edit(s, gen, first, bo, "x"), domain.ErrNotFound)
	isKind(t, "edit under another channel", edit(s, elsewhere, first, ana, "x"), domain.ErrNotFound)
	isKind(t, "edit", edit(s, gen, first, ana, "hello all"), nil)
	if m, _ := s.Message(ctx, ana, gen, first); m.Body != "hello all" || m.EditedAt == nil {
		t.Errorf("edited = %+v", m)
	}
	boSays := post(t, s, gen, bo, "bo's", "")
	isKind(t, "kick bo", s.RemoveMember(ctx, club, bo, ana), nil)
	isKind(t, "edit, kicked", edit(s, gen, boSays, bo, "x"), domain.ErrNotFound)
	isKind(t, "delete, kicked", del(s, gen, boSays, bo), domain.ErrNotFound)
	if m, _ := s.Message(ctx, ana, gen, boSays); m.Body != "bo's" || m.AuthorName != "Bo" {
		t.Errorf("a kicked member's message stays: %+v", m)
	}

	// The author or an admin deletes; the rank is the one at the write.
	member(t, s, club, ana, bo)
	isKind(t, "delete, a member not the author", del(s, gen, first, bo), domain.ErrNotFound)
	isKind(t, "admin bo", s.SetRole(ctx, club, bo, domain.RoleAdmin, ana), nil)
	isKind(t, "delete, an admin", del(s, gen, third, bo), nil)
	isKind(t, "member bo", s.SetRole(ctx, club, bo, domain.RoleMember, ana), nil)
	isKind(t, "delete, demoted", del(s, gen, reply, ana), nil) // ana is its admin, still
	isKind(t, "delete, the author", del(s, gen, boSays, bo), nil)
	isKind(t, "delete twice", del(s, gen, boSays, bo), domain.ErrNotFound)
	isKind(t, "delete, an outsider", del(s, gen, first, cy), domain.ErrNotFound)
	isKind(t, "edit deleted", edit(s, gen, boSays, bo, "x"), domain.ErrNotFound)
	if got := join(page("", "", 50)); got != "hello all" {
		t.Errorf("after deletes: %s", got)
	}
	// A reply to a deleted message says so.
	late := post(t, s, gen, bo, "about third", third)
	if m, _ := s.Message(ctx, ana, gen, late); m.ReplyTo == nil || !m.ReplyTo.Deleted || m.ReplyTo.Body != "" {
		t.Errorf("reply to deleted = %+v", m.ReplyTo)
	}

	if ids, err := s.RoomIDs(ctx, club); err != nil || len(ids) != 2 {
		t.Errorf("member ids = %v, %v", ids, err)
	}
	// Deleting the channel takes its messages, replies included.
	isKind(t, "delete channel", deleteChannel(s, gen), nil)
	_, err = s.Message(ctx, ana, gen, first)
	isKind(t, "after the channel", err, domain.ErrNotFound)
}

func join(ss []string) string {
	out := ""
	for i, s := range ss {
		if i > 0 {
			out += ","
		}
		out += s
	}
	return out
}

// A deleted account's messages are emptied and no longer anyone's, on every way an account goes, leaving kipitchat
// included; leaving a community keeps them. A deletion that forgets them fails.
func TestMessagesOfGoneAccounts(t *testing.T) {
	ctx := context.Background()
	for name, del := range map[string]func(s *Store, ana string) error{
		"own deletion":      func(s *Store, ana string) error { return s.DeleteUser(ctx, ana) },
		"at kipitid":        func(s *Store, _ string) error { return s.People(idp).DeleteUser(ctx, "sub-ana") },
		"leave, not linked": func(s *Store, ana string) error { return s.LeaveUser(ctx, ana) },
		"leave, linked":     func(s *Store, ana string) error { return s.LeaveUser(ctx, ana) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
			if name != "leave, not linked" {
				_, err := s.LinkIdentity(ctx, accounts.ExternalIdentity{UserID: ana, Issuer: idp, Subject: "sub-ana"})
				isKind(t, "link", err, nil)
			}
			club := newCommunity(t, s, bo)
			gen := general(t, s, club)
			member(t, s, club, bo, ana)
			said := post(t, s, gen, ana, "mine", "")
			answer := post(t, s, gen, bo, "yours", said)

			isKind(t, "gone", del(s, ana), nil)
			m, err := s.Message(ctx, bo, gen, said)
			isKind(t, "her message", err, nil)
			r, _ := s.Message(ctx, bo, gen, answer)
			if m.AuthorID != "" || m.AuthorName != "" || m.Body != "" || m.DeletedAt == nil || !r.ReplyTo.Deleted || r.Body != "yours" {
				t.Errorf("deleted, her message = %+v, the reply = %+v", m, r)
			}
		})
	}

	s := newStore(t)
	ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
	club := newCommunity(t, s, bo)
	member(t, s, club, bo, ana)
	post(t, s, general(t, s, club), ana, "mine", "")
	if _, err := s.db.ExecContext(ctx, "DELETE FROM users WHERE id = ?", ana); err == nil {
		t.Error("a deletion that forgets her messages went through")
	}
	isKind(t, "leave the community", s.RemoveMember(ctx, club, ana, ana), nil)
	if ms, _ := s.Messages(ctx, bo, general(t, s, club), "", "", 50); len(ms) != 1 || ms[0].AuthorName != "Ana" {
		t.Errorf("after leaving the community: %+v", ms)
	}
}

// A person kipitid's sync made, who wrote as that person, hands their messages over to the account linking
// to them.
func TestHandOverMessages(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	isKind(t, "person", p.UpsertUser(ctx, client.User{Subject: "sub-ana", Name: "Ana K"}), nil)
	person, err := bySubject(s, "sub-ana")
	isKind(t, "person", err, nil)
	bo := newUser(t, s, "Bo")
	club := newCommunity(t, s, bo)
	member(t, s, club, bo, person.ID)
	said := post(t, s, general(t, s, club), person.ID, "from before", "")
	ana := newUser(t, s, "Ana")
	isKind(t, "hand over", s.HandOver(ctx, accounts.ExternalIdentity{UserID: ana, Issuer: idp, Subject: "sub-ana"}), nil)
	if m, _ := s.Message(ctx, bo, general(t, s, club), said); m.AuthorID != ana || m.Body != "from before" {
		t.Errorf("message = %+v", m)
	}
}

// create, edit and del are the store's writes of a message, mentioning no one, for their error.
func create(s *Store, m domain.Message) error {
	_, err := s.CreateMessage(context.Background(), m, nil)
	return err
}

func edit(s *Store, channel, id, by, body string) error {
	_, _, err := s.EditMessage(context.Background(), channel, id, by, body, nil)
	return err
}

func del(s *Store, channel, id, by string) error {
	_, err := s.DeleteMessage(context.Background(), channel, id, by)
	return err
}

// A GIF message keeps the provider's GIF; its replies say they reply to a GIF, its pushes say "GIF", and deleted it
// keeps no GIF.
func TestGIFMessages(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
	club := newCommunity(t, s, ana)
	gen := general(t, s, club)
	member(t, s, club, ana, bo)
	cat := domain.GIF{Slug: "cat-dance", Width: 498, Height: 280, Title: "Cat"}
	m := domain.Message{ID: ids.New(), ChannelID: gen, AuthorID: ana, Nonce: ids.New(), GIF: &cat}
	isKind(t, "post a GIF", create(s, m), nil)
	got, err := s.Message(ctx, ana, gen, m.ID)
	if err != nil || got.GIF == nil || *got.GIF != cat || got.Body != "" {
		t.Fatalf("GIF message = %+v, %v", got, err)
	}
	reply := post(t, s, gen, bo, "nice", m.ID)
	if r, _ := s.Message(ctx, ana, gen, reply); r.ReplyTo == nil || !r.ReplyTo.GIF || r.GIF != nil {
		t.Errorf("reply = %+v", r)
	}
	session(t, s, "sess-bo", bo, "", time.Now())
	subscribe(t, s, bo, "sess-bo", "https://push/bo")
	isKind(t, "bo all", s.SetCommunityNotify(ctx, club, bo, domain.NotifyAll), nil)
	if ts, err := s.PushTargets(ctx, m.ID, false); err != nil || len(ts) != 1 || ts[0].Body != "GIF" {
		t.Errorf("push targets = %+v, %v", ts, err)
	}
	_, err = s.DeleteMessage(ctx, gen, m.ID, ana)
	isKind(t, "delete", err, nil)
	if got, _ := s.Message(ctx, ana, gen, m.ID); got.GIF != nil || got.DeletedAt == nil {
		t.Errorf("deleted = %+v", got)
	}
}
