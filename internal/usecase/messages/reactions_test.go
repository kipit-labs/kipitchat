package messages

import (
	"errors"
	"fmt"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/limit"
)

func TestReact(t *testing.T) {
	s, msgs, _ := club(t)
	m := send(t, s, "own", "hi")
	for i, c := range []struct{ on, changed bool }{{true, true}, {true, false}, {false, true}, {false, false}} {
		if got, changed, err := s.React(ctx, "mem", "gen", m.ID, "👍", c.on); err != nil || changed != c.changed || got.ID != m.ID {
			t.Errorf("%d: %+v, %v, %v", i, got, changed, err)
		}
	}
	for _, e := range []string{"", "👎", "👍👍", "a"} {
		_, _, err := s.React(ctx, "mem", "gen", m.ID, e, true)
		is(t, "with "+e, err, ErrInvalidReaction)
	}
	_, _, err := s.React(ctx, "out", "gen", m.ID, "👍", true)
	is(t, "a stranger", err, domain.ErrNotFound)
	_, _, err = s.React(ctx, "mem", "chat", m.ID, "👍", true)
	is(t, "another channel", err, domain.ErrNotFound)

	for i := range MaxReactions {
		msgs.msgs[0].Reactions = append(msgs.msgs[0].Reactions, domain.Reaction{Emoji: "👍", UserID: fmt.Sprint(i)})
	}
	_, _, err = s.React(ctx, "mem", "gen", m.ID, "👍", true)
	is(t, "full", err, ErrTooManyReactions)

	msgs.err = errors.New("disk")
	for _, on := range []bool{true, false} {
		if _, changed, err := s.React(ctx, "adm", "gen", m.ID, "👍", on); err == nil || changed {
			t.Errorf("on a store that fails: %v, %v", changed, err)
		}
	}
	msgs.err = nil

	_, err = s.Delete(ctx, "own", "gen", m.ID)
	is(t, "delete", err, nil)
	_, _, err = s.React(ctx, "mem", "gen", m.ID, "👍", true)
	is(t, "deleted", err, domain.ErrNotFound)
}

// In a conversation of friends no more, no one reacts, and each still takes theirs back.
func TestReactFriendsNoMore(t *testing.T) {
	s, msgs, _ := club(t)
	msgs.msgs = []domain.Message{{ID: "m1", ChannelID: "ex", AuthorID: "own", Body: "hi", Reactions: []domain.Reaction{{Emoji: "👍", UserID: "mem"}}}}
	_, _, err := s.React(ctx, "mem", "ex", "m1", "🎉", true)
	is(t, "react", err, domain.ErrForbidden)
	if _, changed, err := s.React(ctx, "mem", "ex", "m1", "👍", false); err != nil || !changed {
		t.Errorf("take back: %v, %v", changed, err)
	}
}

func TestReactLimit(t *testing.T) {
	s, _, _ := club(t)
	m := send(t, s, "own", "hi")
	for i := range reacts {
		_, _, err := s.React(ctx, "mem", "gen", m.ID, "👍", i%2 == 0)
		is(t, "react", err, nil)
	}
	_, _, err := s.React(ctx, "mem", "gen", m.ID, "👍", true)
	is(t, "one too many", err, limit.ErrRateLimited)
	_, _, err = s.React(ctx, "adm", "gen", m.ID, "👍", true)
	is(t, "someone else", err, nil)
}
