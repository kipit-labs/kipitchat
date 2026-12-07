// Package directs holds the rules of private conversations: between two friends, each of whom reads them still once
// they are friends no more, without writing.
package directs

import (
	"context"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

var ErrNotFriends = domain.Coded(domain.ErrForbidden, "not_friends", "only friends write to each other")

// Service runs the conversations' rules for the signed-in user, me in every call. A conversation I'm not in is not
// found.
type Service struct {
	repo domain.DirectRepository
}

func NewService(repo domain.DirectRepository) *Service { return &Service{repo: repo} }

// List are my conversations, the latest first, then my friends without one.
func (s *Service) List(ctx context.Context, me string) ([]domain.Direct, error) {
	return s.repo.Directs(ctx, me)
}

// Open is my conversation with friend other, made when we have none.
func (s *Service) Open(ctx context.Context, me, other string) (domain.Direct, error) {
	d, err := s.repo.OpenDirect(ctx, ids.New(), me, other)
	if domain.IsKind(err, domain.ErrNotFound) {
		err = ErrNotFriends // or nobody: an id tells nothing
	}
	return d, err
}

// Get is my conversation in the channel.
func (s *Service) Get(ctx context.Context, me, channelID string) (domain.Direct, error) {
	return s.repo.Direct(ctx, me, channelID)
}

// Write is nil when I may write in the conversation: we are friends still.
func (s *Service) Write(ctx context.Context, me, channelID string) error {
	d, err := s.repo.Direct(ctx, me, channelID)
	if err == nil && !d.Friends {
		err = ErrNotFriends
	}
	return err
}
