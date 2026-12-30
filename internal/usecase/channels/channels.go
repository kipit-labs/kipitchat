// Package channels holds the rules of a community's channels: every member sees them but the private ones, which are
// for the owner, the admins and the members they add; its admins add, rename, reorder and delete them.
package channels

import (
	"context"
	"slices"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
)

var (
	ErrInvalidName  = domain.Coded(domain.ErrInvalid, "invalid_channel_name", "a channel's name is 1 to 100 characters")
	ErrInvalidKind  = domain.Coded(domain.ErrInvalid, "invalid_channel_kind", "a channel is text or voice")
	ErrInvalidOrder = domain.Coded(domain.ErrInvalid, "invalid_channel_order", "list each of the community's channels once")
)

// Service runs the channels' rules for the signed-in user, me in every call; who is in a community, and their role,
// is the communities' Service's to tell. A channel I'm not in is not found.
type Service struct {
	repo        domain.ChannelRepository
	communities *communities.Service
}

func NewService(repo domain.ChannelRepository, c *communities.Service) *Service {
	return &Service{repo: repo, communities: c}
}

// List are the community's channels I'm in, in order, for its members.
func (s *Service) List(ctx context.Context, me, communityID string) ([]domain.Channel, error) {
	if _, err := s.communities.Member(ctx, me, communityID); err != nil {
		return nil, err
	}
	return s.repo.Channels(ctx, me, communityID)
}

// manager is me in the community, if I may manage its channels: not found for no member.
func (s *Service) manager(ctx context.Context, me, communityID string) error {
	m, err := s.communities.Member(ctx, me, communityID)
	if err != nil {
		return err
	}
	if !domain.Can(m, domain.ManageChannels) {
		return communities.ErrNotAllowed
	}
	return nil
}

// channel is the channel id, if I may manage it.
func (s *Service) channel(ctx context.Context, me, id string) (domain.Channel, error) {
	c, err := s.repo.Channel(ctx, me, id)
	if err != nil {
		return c, err
	}
	return c, s.manager(ctx, me, c.CommunityID)
}

// Create adds a channel at the end of the community's. A private one starts with its owner and admins alone.
func (s *Service) Create(ctx context.Context, me, communityID string, kind domain.ChannelKind, name string, private bool) (domain.Channel, error) {
	if err := s.manager(ctx, me, communityID); err != nil {
		return domain.Channel{}, err
	}
	if kind != domain.ChannelText && kind != domain.ChannelVoice {
		return domain.Channel{}, ErrInvalidKind
	}
	name, err := communities.Name(name, ErrInvalidName)
	if err != nil {
		return domain.Channel{}, err
	}
	return s.repo.CreateChannel(ctx, domain.Channel{ID: ids.New(), CommunityID: communityID, Kind: kind, Name: name, Private: private}, me)
}

func (s *Service) Rename(ctx context.Context, me, id, name string) (domain.Channel, error) {
	c, err := s.channel(ctx, me, id)
	if err != nil {
		return c, err
	}
	if c.Name, err = communities.Name(name, ErrInvalidName); err != nil {
		return domain.Channel{}, err
	}
	return c, s.repo.RenameChannel(ctx, id, c.Name, me)
}

func (s *Service) Delete(ctx context.Context, me, id string) error {
	if _, err := s.channel(ctx, me, id); err != nil {
		return err
	}
	return s.repo.DeleteChannel(ctx, id, me)
}

// Order puts the community's channels in the order of ids, each of them once.
func (s *Service) Order(ctx context.Context, me, communityID string, ids []string) ([]domain.Channel, error) {
	if err := s.manager(ctx, me, communityID); err != nil {
		return nil, err
	}
	if err := s.repo.OrderChannels(ctx, communityID, ids, me); domain.IsKind(err, domain.ErrInvalid) {
		return nil, ErrInvalidOrder
	} else if err != nil {
		return nil, err
	}
	return s.repo.Channels(ctx, me, communityID)
}

// OrderShowsTo are the people whose own channels the order of ids moves, asked before Order: who isn't in a private
// channel isn't told that it moved.
func (s *Service) OrderShowsTo(ctx context.Context, me, communityID string, ids []string) ([]string, error) {
	if err := s.manager(ctx, me, communityID); err != nil {
		return nil, err
	}
	chs, err := s.repo.Channels(ctx, me, communityID) // all of them: me manages them
	if err != nil {
		return nil, err
	}
	var before []string
	in := map[string]map[string]bool{} // who is in each private channel
	for _, c := range chs {
		before = append(before, c.ID)
		if c.Private {
			people, err := s.communities.Audience(ctx, c.ID)
			if err != nil {
				return nil, err
			}
			in[c.ID] = map[string]bool{}
			for _, u := range people {
				in[c.ID][u] = true
			}
		}
	}
	everyone, err := s.communities.Audience(ctx, communityID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(everyone, func(user string) bool {
		hidden := func(id string) bool { return in[id] != nil && !in[id][user] }
		return slices.Equal(slices.DeleteFunc(slices.Clone(before), hidden), slices.DeleteFunc(slices.Clone(ids), hidden))
	}), nil
}

// Members are who is in the channel, for those in it.
func (s *Service) Members(ctx context.Context, me, id string) ([]domain.Member, error) {
	if _, err := s.repo.Channel(ctx, me, id); err != nil {
		return nil, err
	}
	return s.repo.ChannelMembers(ctx, id)
}

// Add lets user, a member of the community, in the private channel.
func (s *Service) Add(ctx context.Context, me, id, user string) error {
	if _, err := s.channel(ctx, me, id); err != nil {
		return err
	}
	return s.repo.AddToChannel(ctx, id, user, me)
}

// Remove takes user out of the private channel. An admin stays in it by their role.
func (s *Service) Remove(ctx context.Context, me, id, user string) error {
	if _, err := s.channel(ctx, me, id); err != nil {
		return err
	}
	return s.repo.RemoveFromChannel(ctx, id, user, me)
}
