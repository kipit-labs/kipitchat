// Package communities holds the rules of communities: who creates, renames and deletes one, who is in it with which
// role, kicks and bans, and the invite links people join through.
package communities

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
	"github.com/kipit-labs/kipitchat/internal/usecase/limit"
)

// MaxName is the longest community or channel name, in characters.
const MaxName = 100

var (
	ErrInvalidName      = domain.Coded(domain.ErrInvalid, "invalid_community_name", "a community's name is 1 to 100 characters")
	ErrNotAllowed       = domain.Coded(domain.ErrForbidden, "not_allowed", "your role in this community doesn't allow this")
	ErrInvalidRole      = domain.Coded(domain.ErrInvalid, "invalid_role", "a role is owner, admin or member")
	ErrOwnerCannotLeave = domain.Coded(domain.ErrConflict, "owner_cannot_leave", "hand the community on or delete it first")
)

// Service runs the communities' rules for the signed-in user, me in every call. A user who isn't a member of a
// community gets not found for it, whatever they ask: a community's id tells nothing to outsiders.
type Service struct {
	repo  domain.CommunityRepository
	joins *limit.Limiter
}

func NewService(repo domain.CommunityRepository) *Service {
	return &Service{repo: repo, joins: limit.New(joinsPerHour, time.Hour)}
}

// Name is name trimmed, if it is a valid community or channel name; err otherwise.
func Name(name string, err error) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > MaxName {
		return "", err
	}
	return name, nil
}

// Create makes a community with me as its owner and a first text channel, general.
func (s *Service) Create(ctx context.Context, me, name string) (domain.Community, error) {
	name, err := Name(name, ErrInvalidName)
	if err != nil {
		return domain.Community{}, err
	}
	c := domain.Community{ID: ids.New(), Name: name, OwnerID: me}
	general := domain.Channel{ID: ids.New(), CommunityID: c.ID, Kind: domain.ChannelText, Name: "general"}
	if err := s.repo.CreateCommunity(ctx, c, general); err != nil {
		return domain.Community{}, err
	}
	return s.Get(ctx, me, c.ID)
}

// List are my communities, in the order I joined them.
func (s *Service) List(ctx context.Context, me string) ([]domain.Community, error) {
	return s.repo.Communities(ctx, me)
}

// Member is me in the community: not found when I'm not a member.
func (s *Service) Member(ctx context.Context, me, id string) (domain.Member, error) {
	return s.repo.Member(ctx, id, me)
}

// may is me in the community if I may do a there: not found for no member, ErrNotAllowed for a role short of it.
func (s *Service) may(ctx context.Context, me, id string, a domain.Action) (domain.Member, error) {
	m, err := s.repo.Member(ctx, id, me)
	if err != nil {
		return m, err
	}
	if !domain.Can(m, a) {
		return m, ErrNotAllowed
	}
	return m, nil
}

// Get is the community with my role in it.
func (s *Service) Get(ctx context.Context, me, id string) (domain.Community, error) {
	m, err := s.Member(ctx, me, id)
	if err != nil {
		return domain.Community{}, err
	}
	c, err := s.repo.Community(ctx, id)
	c.Role, c.Notify = m.Role, m.Notify
	return c, err
}

// SetNotify sets what the community pushes me: all, mentions or none.
func (s *Service) SetNotify(ctx context.Context, me, id string, level domain.NotifyLevel) error {
	if !level.Valid() {
		return domain.ErrInvalidNotify
	}
	return s.repo.SetCommunityNotify(ctx, id, me, level)
}

// Rename is the admins'.
func (s *Service) Rename(ctx context.Context, me, id, name string) (domain.Community, error) {
	if _, err := s.may(ctx, me, id, domain.EditCommunity); err != nil {
		return domain.Community{}, err
	}
	name, err := Name(name, ErrInvalidName)
	if err != nil {
		return domain.Community{}, err
	}
	if err := s.repo.RenameCommunity(ctx, id, name); err != nil {
		return domain.Community{}, err
	}
	return s.Get(ctx, me, id)
}

// Delete is the owner's: the community goes with its channels, members, bans and invites.
func (s *Service) Delete(ctx context.Context, me, id string) error {
	if _, err := s.may(ctx, me, id, domain.DeleteCommunity); err != nil {
		return err
	}
	return s.repo.DeleteCommunity(ctx, id)
}

// Members of the community, for its members.
func (s *Service) Members(ctx context.Context, me, id string) ([]domain.Member, error) {
	if _, err := s.Member(ctx, me, id); err != nil {
		return nil, err
	}
	return s.repo.Members(ctx, id)
}

// Audience are the people of a room, a community or a channel by its id, who alone get its events: no one asks, so no
// one is me.
func (s *Service) Audience(ctx context.Context, room string) ([]string, error) {
	return s.repo.RoomIDs(ctx, room)
}

// target is me, allowed to manage members and outranking the member user; not found for a user who isn't a member.
func (s *Service) target(ctx context.Context, me, id, user string) (domain.Member, error) {
	actor, err := s.may(ctx, me, id, domain.ManageMembers)
	if err != nil {
		return actor, err
	}
	if user == me {
		return actor, accounts.ErrSelf
	}
	m, err := s.repo.Member(ctx, id, user)
	if err != nil {
		return actor, err
	}
	if !domain.Outranks(actor.Role, m.Role) {
		return actor, ErrNotAllowed
	}
	return actor, nil
}

// Remove kicks user out (an admin, of a member they outrank), or, user being me, leaves. The owner can't leave: they
// hand the community on or delete it. A kicked member may join again with an invite; a banned one may not.
func (s *Service) Remove(ctx context.Context, me, id, user string) error {
	if user == me {
		m, err := s.Member(ctx, me, id)
		if err != nil {
			return err
		}
		if m.Role == domain.RoleOwner {
			return ErrOwnerCannotLeave
		}
		return s.repo.RemoveMember(ctx, id, me, me)
	}
	if _, err := s.target(ctx, me, id, user); err != nil {
		return err
	}
	return s.repo.RemoveMember(ctx, id, user, me)
}

// SetRole gives user role: an admin, to a member they outrank, never a role above their own. The owner giving
// "owner" hands the community on, and stays an admin.
func (s *Service) SetRole(ctx context.Context, me, id, user string, role domain.Role) error {
	if !role.Valid() {
		return ErrInvalidRole
	}
	actor, err := s.target(ctx, me, id, user)
	if err != nil {
		return err
	}
	if !domain.MayGrant(actor.Role, role) {
		return ErrNotAllowed
	}
	if role == domain.RoleOwner {
		return s.repo.HandOn(ctx, id, me, user)
	}
	return s.repo.SetRole(ctx, id, user, role, me)
}
