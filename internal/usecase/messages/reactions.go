package messages

import (
	"context"
	"slices"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const (
	// MaxReactions is how many reactions a message takes, everyone's and every emoji's together: each comes with the
	// message, with who made it.
	MaxReactions = 100
	// reacts per reactWindow a person, taken back ones included.
	reacts      = 20
	reactWindow = 10 * time.Second
)

// Emojis are those to react with, the app's (web/src/features/messages/tally.ts).
var Emojis = []string{"👍", "❤️", "😂", "😮", "😢", "🎉"}

var (
	ErrInvalidReaction  = domain.Coded(domain.ErrInvalid, "invalid_reaction", "not an emoji to react with")
	ErrTooManyReactions = domain.Coded(domain.ErrConflict, "too_many_reactions", "the message has as many reactions as it can take")
)

// React adds my emoji to the message, or takes it back (on false): whoever may write in the channel reacts there, and
// takes back their own even when they no longer may. changed is false when it was so already. It marks nothing unread
// and pushes nothing.
func (s *Service) React(ctx context.Context, me, channelID, id, emoji string, on bool) (m domain.Message, changed bool, err error) {
	if !slices.Contains(Emojis, emoji) {
		return m, false, ErrInvalidReaction
	}
	m, member, err := s.message(ctx, me, channelID, id)
	if err == nil && on {
		err = s.mayWrite(ctx, member, channelID)
	}
	if err == nil {
		err = s.reacts.Take(me)
	}
	if err != nil {
		return domain.Message{}, false, err
	}
	if !on {
		changed, err = s.repo.RemoveReaction(ctx, channelID, id, me, emoji)
		return m, changed, err
	}
	changed, err = s.repo.AddReaction(ctx, channelID, id, me, emoji, MaxReactions)
	if domain.IsKind(err, domain.ErrConflict) {
		err = ErrTooManyReactions
	}
	if err != nil || !changed {
		return m, false, err
	}
	m, err = s.repo.Message(ctx, me, channelID, id)
	return m, err == nil, err
}
