package messages

import (
	"context"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// Unreads are mine in each text channel of my communities.
func (s *Service) Unreads(ctx context.Context, me string) ([]domain.Unread, error) {
	return s.reads.Unreads(ctx, me)
}

// MarkRead has me have read the text channel up to the message id, and returns where I am in it now: not found for a
// channel I'm not a member of, a voice channel, or a message not of the channel. A message before the last I read
// changes nothing.
func (s *Service) MarkRead(ctx context.Context, me, channelID, id string) (domain.Unread, error) {
	if _, _, err := s.channel(ctx, me, channelID); err != nil {
		return domain.Unread{}, err
	}
	if err := s.reads.MarkRead(ctx, me, channelID, id); err != nil {
		return domain.Unread{}, err
	}
	return s.reads.Unread(ctx, me, channelID)
}

// SetNotify sets what the text channel pushes me: all, mentions, none, or "" for what my community does.
func (s *Service) SetNotify(ctx context.Context, me, channelID string, level domain.NotifyLevel) error {
	if level != "" && !level.Valid() {
		return domain.ErrInvalidNotify
	}
	if _, _, err := s.channel(ctx, me, channelID); err != nil {
		return err
	}
	return s.reads.SetChannelNotify(ctx, me, channelID, level)
}
