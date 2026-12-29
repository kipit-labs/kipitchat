package messages

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
	"github.com/kipit-labs/kipitchat/internal/usecase/directs"
	"github.com/kipit-labs/kipitchat/internal/usecase/gifs"
)

var ctx = context.Background()

// is fails the test unless err is want (nil for none), or of its kind.
func is(t *testing.T, what string, err, want error) {
	t.Helper()
	if want == nil && err != nil || want != nil && !errors.Is(err, want) && !domain.IsKind(err, want) {
		t.Fatalf("%s: err = %v, want %v", what, err, want)
	}
}

// club has an owner, an admin and a member; "out" is in no community.
func club(t *testing.T) (*Service, *fakeMessages, fakeMembers) {
	t.Helper()
	members := fakeMembers{roles: map[string]domain.Role{"own": domain.RoleOwner, "adm": domain.RoleAdmin, "mem": domain.RoleMember}}
	msgs := &fakeMessages{}
	msgs.mayDelete = func(by string) bool { return domain.Can(domain.Member{Role: members.roles[by]}, domain.DeleteMessages) }
	return NewService(msgs, &fakeReads{}, fakeChannels{}, communities.NewService(members), directs.NewService(fakeDirects{}), gifs.NewService(&fakeGIFs{}, slog.Default()),
		&fakePictures{files: map[string]string{}}, &fakeLoose{due: map[string]time.Time{}}, 2<<20), msgs, members
}

func send(t *testing.T, s *Service, me, body string) domain.Message {
	t.Helper()
	m, created, err := s.Send(ctx, me, "gen", Draft{Nonce: body + me, Body: body})
	if err != nil || !created {
		t.Fatalf("send %q: %v, %v", body, created, err)
	}
	return m
}

func TestSend(t *testing.T) {
	s, msgs, _ := club(t)
	m, created, err := s.Send(ctx, "mem", "gen", Draft{Nonce: "n1", Body: "  hello  "})
	if err != nil || !created || m.Body != "hello" || m.AuthorID != "mem" || m.ID == "" {
		t.Fatalf("send = %+v, %v, %v", m, created, err)
	}
	// The same nonce again, after a network failure: the same message.
	again, created, err := s.Send(ctx, "mem", "gen", Draft{Nonce: "n1", Body: "hello"})
	if err != nil || created || again.ID != m.ID || len(msgs.msgs) != 1 {
		t.Fatalf("resend = %+v, %v, %v", again, created, err)
	}
	_, _, err = s.Send(ctx, "own", "gen", Draft{Nonce: "n1", Body: "mine"})
	is(t, "someone else's nonce is theirs", err, nil)
	_, created, err = s.Send(ctx, "mem", "chat", Draft{Nonce: "n1", Body: "hello"})
	is(t, "the same nonce in another channel", err, nil)
	if !created {
		t.Error("another channel gave the first message")
	}

	for name, c := range map[string]struct {
		me, channel string
		d           Draft
		want        error
	}{
		"outsider":             {"out", "gen", Draft{Nonce: "x", Body: "hi"}, domain.ErrNotFound},
		"another community":    {"mem", "away", Draft{Nonce: "x", Body: "hi"}, domain.ErrNotFound},
		"no channel":           {"mem", "nope", Draft{Nonce: "x", Body: "hi"}, domain.ErrNotFound},
		"voice channel":        {"mem", "voice", Draft{Nonce: "x", Body: "hi"}, domain.ErrNotFound},
		"blank":                {"mem", "gen", Draft{Nonce: "x", Body: " \n\t"}, ErrInvalidBody},
		"too long":             {"mem", "gen", Draft{Nonce: "x", Body: strings.Repeat("é", MaxBody+1)}, ErrInvalidBody},
		"no nonce":             {"mem", "gen", Draft{Body: "hi"}, domain.ErrInvalid},
		"nonce too long":       {"mem", "gen", Draft{Nonce: strings.Repeat("n", 65), Body: "hi"}, domain.ErrInvalid},
		"nonce of another one": {"mem", "away", Draft{Nonce: "n1", Body: "hi"}, domain.ErrNotFound},
		"reply to nothing":     {"mem", "gen", Draft{Nonce: "x", Body: "hi", ReplyTo: "nope"}, domain.ErrNotFound},
	} {
		_, _, err := s.Send(ctx, c.me, c.channel, c.d)
		is(t, name, err, c.want)
	}
	_, _, err = s.Send(ctx, "mem", "gen", Draft{Nonce: "x", Body: strings.Repeat("é", MaxBody)})
	is(t, "longest", err, nil)

	// A reply points at a message of the same channel, not deleted.
	r, _, err := s.Send(ctx, "own", "gen", Draft{Nonce: "r", Body: "re", ReplyTo: m.ID})
	if err != nil || r.ReplyTo == nil || r.ReplyTo.ID != m.ID {
		t.Fatalf("reply = %+v, %v", r, err)
	}
	msgs.msgs = append(msgs.msgs, domain.Message{ID: "elsewhere", ChannelID: "away", AuthorID: "x", Nonce: "e"})
	_, _, err = s.Send(ctx, "own", "gen", Draft{Nonce: "r2", Body: "re", ReplyTo: "elsewhere"})
	is(t, "reply to another channel's", err, domain.ErrNotFound)
	_, err = s.Delete(ctx, "mem", "gen", m.ID)
	is(t, "delete", err, nil)
	_, _, err = s.Send(ctx, "own", "gen", Draft{Nonce: "r3", Body: "re", ReplyTo: m.ID})
	is(t, "reply to deleted", err, domain.ErrNotFound)

	msgs.err = errors.New("disk full")
	_, _, err = s.Send(ctx, "adm", "gen", Draft{Nonce: "f", Body: "x"})
	is(t, "store fails", err, msgs.err)
}

// 5 messages per 5 seconds per person and channel; a resend doesn't count.
func TestSendRateLimited(t *testing.T) {
	s, _, _ := club(t)
	at := time.Now()
	s.sends.Now = func() time.Time { return at }
	for i := range sends {
		send(t, s, "mem", strings.Repeat("x", i+1))
	}
	_, _, err := s.Send(ctx, "mem", "gen", Draft{Nonce: "x" + "mem", Body: "x"})
	is(t, "a resend", err, nil)
	_, _, err = s.Send(ctx, "mem", "gen", Draft{Nonce: "sixth", Body: "sixth"})
	var ce *domain.Error
	if !errors.As(err, &ce) || ce.Code != "rate_limited" || ce.Params["retry_after"] != 6 {
		t.Fatalf("sixth: %v", err)
	}
	send(t, s, "own", "someone else")
	at = at.Add(sendWindow)
	send(t, s, "mem", "later")
}

// Across channels, 10 messages per 5 seconds per person.
func TestSendRateLimitedAcrossChannels(t *testing.T) {
	s, _, _ := club(t)
	at := time.Now()
	s.sends.Now = func() time.Time { return at }
	s.allSends.Now = s.sends.Now
	for i, ch := range []string{"gen", "gen", "gen", "gen", "chat", "chat", "chat", "chat", "news", "news"} {
		if _, _, err := s.Send(ctx, "mem", ch, Draft{Nonce: fmt.Sprint(i), Body: "x"}); err != nil {
			t.Fatalf("message %d: %v", i, err)
		}
	}
	_, _, err := s.Send(ctx, "mem", "news", Draft{Nonce: "eleventh", Body: "x"})
	var ce *domain.Error
	if !errors.As(err, &ce) || ce.Code != "rate_limited" {
		t.Fatalf("eleventh: %v", err)
	}
	at = at.Add(sendWindow)
	if _, _, err := s.Send(ctx, "mem", "news", Draft{Nonce: "later", Body: "x"}); err != nil {
		t.Errorf("later: %v", err)
	}
}

// Only the author edits; the author or an admin deletes; a deleted message is gone for both.
func TestEditAndDelete(t *testing.T) {
	s, msgs, members := club(t)
	m := send(t, s, "mem", "hello")
	_, err := s.Edit(ctx, "own", "gen", m.ID, "x")
	is(t, "the owner edits a member's", err, communities.ErrNotAllowed)
	_, err = s.Edit(ctx, "out", "gen", m.ID, "x")
	is(t, "an outsider edits", err, domain.ErrNotFound)
	_, err = s.Edit(ctx, "mem", "away", m.ID, "x")
	is(t, "under another channel", err, domain.ErrNotFound)
	_, err = s.Edit(ctx, "mem", "gen", m.ID, " ")
	is(t, "blank", err, ErrInvalidBody)
	e, err := s.Edit(ctx, "mem", "gen", m.ID, " hello all ")
	if err != nil || e.Body != "hello all" || e.EditedAt == nil {
		t.Fatalf("edit = %+v, %v", e, err)
	}

	other := send(t, s, "own", "the owner's")
	_, err = s.Delete(ctx, "mem", "gen", other.ID)
	is(t, "a member deletes the owner's", err, communities.ErrNotAllowed)
	_, err = s.Delete(ctx, "out", "gen", other.ID)
	is(t, "an outsider deletes", err, domain.ErrNotFound)
	d, err := s.Delete(ctx, "adm", "gen", other.ID)
	if err != nil || d.ID != other.ID || d.Body != "" || d.CommunityID != other.CommunityID {
		t.Fatalf("admin deletes = %+v, %v", d, err)
	}
	_, err = s.Delete(ctx, "adm", "gen", other.ID)
	is(t, "twice", err, domain.ErrNotFound)
	_, err = s.Edit(ctx, "own", "gen", other.ID, "back")
	is(t, "edit deleted", err, domain.ErrNotFound)

	// The admin demoted between the read and the write: the store refuses.
	third := send(t, s, "own", "third")
	msgs.mayDelete = func(string) bool { return false }
	_, err = s.Delete(ctx, "adm", "gen", third.ID)
	is(t, "demoted at the write", err, domain.ErrNotFound)
	_, err = s.Delete(ctx, "mem", "gen", m.ID)
	is(t, "the author deletes", err, nil)
	delete(members.roles, "own")
	_, err = s.Delete(ctx, "own", "gen", third.ID)
	is(t, "the author, gone from the community", err, domain.ErrNotFound)
}

func TestHistoryAndTyping(t *testing.T) {
	s, _, _ := club(t)
	var all []domain.Message
	for i := range PageSize + 2 {
		all = append(all, send(t, s, []string{"own", "adm", "mem"}[i%3], strings.Repeat("m", i+1)))
		s.sends.Now = func() time.Time { return time.Now().Add(time.Duration(i) * sendWindow) }
		s.allSends.Now = s.sends.Now
	}
	page, err := s.History(ctx, "mem", "gen", "", "")
	if err != nil || len(page) != PageSize || page[0].ID != all[2].ID || page[PageSize-1].ID != all[PageSize+1].ID {
		t.Fatalf("newest: %d, %v", len(page), err)
	}
	if page, _ := s.History(ctx, "mem", "gen", all[2].ID, ""); len(page) != 2 || page[1].ID != all[1].ID {
		t.Errorf("before: %+v", page)
	}
	if page, _ := s.History(ctx, "mem", "gen", "", all[PageSize].ID); len(page) != 1 || page[0].ID != all[PageSize+1].ID {
		t.Errorf("after: %+v", page)
	}
	_, err = s.History(ctx, "mem", "gen", all[2].ID, all[1].ID)
	is(t, "before and after", err, domain.ErrInvalid)
	_, err = s.History(ctx, "out", "gen", "", "")
	is(t, "outsider", err, domain.ErrNotFound)
	_, err = s.History(ctx, "mem", "away", "", "")
	is(t, "another community", err, domain.ErrNotFound)

	if c, err := s.Typing(ctx, "mem", "gen"); err != nil || c.CommunityID != "club" {
		t.Errorf("typing = %+v, %v", c, err)
	}
	for _, c := range []struct{ me, channel string }{{"out", "gen"}, {"mem", "away"}, {"mem", "voice"}, {"mem", "nope"}} {
		_, err := s.Typing(ctx, c.me, c.channel)
		is(t, "typing "+c.me+" in "+c.channel, err, domain.ErrNotFound)
	}
}

// A GIF message is a GIF the provider has, found from its slug, with no text; it can't be edited, and with GIFs off
// there is none.
func TestSendGIF(t *testing.T) {
	s, _, _ := club(t)
	first := send(t, s, "own", "look")
	m, created, err := s.Send(ctx, "mem", "gen", Draft{Nonce: "g1", GIF: "cat-dance", Body: " ", ReplyTo: first.ID})
	if err != nil || !created || m.GIF == nil || *m.GIF != catGIF || m.Body != "" || m.ReplyTo == nil {
		t.Fatalf("GIF = %+v, %v, %v", m, created, err)
	}
	if !slices.Equal(m.Mentioned, []string{"own"}) {
		t.Errorf("a GIF replying mentions the author replied to: %v", m.Mentioned)
	}
	_, _, err = s.Send(ctx, "mem", "gen", Draft{Nonce: "g2", GIF: "cat-dance", Body: "and text"})
	is(t, "a GIF with text", err, ErrInvalidBody)
	_, _, err = s.Send(ctx, "mem", "gen", Draft{Nonce: "g3", GIF: "https://evil.example/x.gif"})
	is(t, "not a slug", err, gifs.ErrInvalid)
	_, _, err = s.Send(ctx, "mem", "gen", Draft{Nonce: "g4", GIF: "no-such"})
	is(t, "unknown GIF", err, gifs.ErrInvalid)
	_, err = s.Edit(ctx, "mem", "gen", m.ID, "words")
	is(t, "edit a GIF", err, domain.ErrInvalid)

	members := fakeMembers{roles: map[string]domain.Role{"mem": domain.RoleMember}}
	off := NewService(&fakeMessages{}, &fakeReads{}, fakeChannels{}, communities.NewService(members), directs.NewService(fakeDirects{}), gifs.NewService(nil, slog.Default()), nil, nil, 0)
	_, _, err = off.Send(ctx, "mem", "gen", Draft{Nonce: "g5", GIF: "cat-dance"})
	is(t, "GIFs off", err, gifs.ErrOff)
}

// A GIF the provider can't give (it is down, or hasn't it) uses none of the sender's sends.
func TestFailedGIFsTakeNoSend(t *testing.T) {
	s, _, _ := club(t)
	for i := range sends + 1 {
		_, _, err := s.Send(ctx, "mem", "gen", Draft{Nonce: fmt.Sprint("g", i), GIF: "no-such"})
		is(t, "unknown GIF", err, gifs.ErrInvalid)
	}
	send(t, s, "mem", "still sends")
}
