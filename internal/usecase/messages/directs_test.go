package messages

import (
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
	"github.com/kipit-labs/kipitchat/internal/usecase/directs"
)

// A private conversation is its two people's alone; what they write mentions no one, and neither deletes the other's.
func TestDirect(t *testing.T) {
	s, msgs, _ := club(t)
	m, created, err := s.Send(ctx, "mem", "dm", Draft{Nonce: "n", Body: "hi @everyone @pal"})
	if err != nil || !created || len(msgs.mentions[m.ID]) != 0 {
		t.Fatalf("send = %+v, %v, %v, mentions %v", m, created, err, msgs.mentions[m.ID])
	}
	_, err = s.Typing(ctx, "pal", "dm")
	is(t, "pal types", err, nil)
	_, err = s.History(ctx, "pal", "dm", "", "")
	is(t, "pal reads", err, nil)
	_, err = s.Delete(ctx, "pal", "dm", m.ID)
	is(t, "pal deletes mem's", err, communities.ErrNotAllowed)

	for _, who := range []string{"own", "out"} { // a community's owner is no one here
		_, _, err = s.Send(ctx, who, "dm", Draft{Nonce: "n", Body: "hi"})
		is(t, who+" sends", err, domain.ErrNotFound)
		_, err = s.History(ctx, who, "dm", "", "")
		is(t, who+" reads", err, domain.ErrNotFound)
		_, err = s.Typing(ctx, who, "dm")
		is(t, who+" types", err, domain.ErrNotFound)
		_, err = s.Delete(ctx, who, "dm", m.ID)
		is(t, who+" deletes", err, domain.ErrNotFound)
	}
}

// Friends no more read what they wrote and delete their own, and write nothing: no message, no edit, no typing.
func TestDirectNotFriends(t *testing.T) {
	s, msgs, _ := club(t)
	msgs.msgs = []domain.Message{{ID: "old", ChannelID: "ex", AuthorID: "mem", Body: "then"}}
	_, _, err := s.Send(ctx, "mem", "ex", Draft{Nonce: "n", Body: "hi"})
	is(t, "send", err, directs.ErrNotFriends)
	_, err = s.Edit(ctx, "mem", "ex", "old", "now")
	is(t, "edit", err, directs.ErrNotFriends)
	_, err = s.Typing(ctx, "own", "ex")
	is(t, "type", err, directs.ErrNotFriends)
	_, err = s.History(ctx, "own", "ex", "", "")
	is(t, "read", err, nil)
	_, err = s.Delete(ctx, "mem", "ex", "old")
	is(t, "delete one's own", err, nil)
}

// A call missed is a message of its caller's with no text, which can't be edited; each call its own. Friends no more, or
// out of the conversation, it leaves none.
func TestMissed(t *testing.T) {
	s, msgs, _ := club(t)
	m, err := s.Missed(ctx, "mem", "dm")
	if err != nil || !m.MissedCall || m.AuthorID != "mem" || m.ChannelID != "dm" || m.Body != "" {
		t.Fatalf("missed = %+v, %v", m, err)
	}
	_, err = s.Edit(ctx, "mem", "dm", m.ID, "words")
	is(t, "edit it", err, domain.ErrInvalid)
	_, err = s.Missed(ctx, "mem", "dm")
	is(t, "the next one", err, nil)
	_, err = s.Missed(ctx, "mem", "ex")
	is(t, "friends no more", err, directs.ErrNotFriends)
	_, err = s.Missed(ctx, "out", "dm")
	is(t, "not theirs", err, domain.ErrNotFound)
	if len(msgs.msgs) != 2 {
		t.Errorf("%d messages, want one a call", len(msgs.msgs))
	}
	msgs.err = domain.ErrNotFound // the account goes as it is saved
	_, err = s.Missed(ctx, "mem", "dm")
	is(t, "account gone", err, domain.ErrNotFound)
}
