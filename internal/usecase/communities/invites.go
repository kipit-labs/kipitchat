package communities

import (
	"context"
	"crypto/rand"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const (
	// joinsPerHour is how many invites a user may try to join through in an hour.
	joinsPerHour = 10
	// MaxInviteUses and MaxInviteAge bound an invite's limits.
	MaxInviteUses = 1000
	MaxInviteAge  = 30 * 24 * time.Hour
)

var (
	ErrInvalidInvite = domain.Coded(domain.ErrNotFound, "community_invite_invalid", "this invite link is invalid, used up, expired or revoked")
	ErrBanned        = domain.Coded(domain.ErrForbidden, "banned_from_community", "you are banned from this community")
	ErrInviteLimits  = domain.Coded(domain.ErrInvalid, "invalid_invite_limits", "an invite is used up to 1000 times and lasts up to 30 days")
	ErrRateLimited   = domain.Coded(domain.ErrLimited, "rate_limited", "too many tries: wait a little")
)

// Ban keeps user out of the community, a member taken out first: an admin, of someone they outrank (a user who isn't
// a member may be banned too, so they can't join again).
func (s *Service) Ban(ctx context.Context, me, id, user, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > accounts.MaxBanReason {
		return accounts.ErrReasonTooLong
	}
	if _, err := s.target(ctx, me, id, user); err != nil {
		return err
	}
	return s.repo.BanUser(ctx, domain.Ban{CommunityID: id, UserID: user, By: me, Reason: reason})
}

// Unban lifts a ban: an admin's.
func (s *Service) Unban(ctx context.Context, me, id, user string) error {
	if _, err := s.may(ctx, me, id, domain.ManageMembers); err != nil {
		return err
	}
	return s.repo.Unban(ctx, id, user)
}

// Bans are the community's, for its admins.
func (s *Service) Bans(ctx context.Context, me, id string) ([]domain.Ban, error) {
	if _, err := s.may(ctx, me, id, domain.ManageMembers); err != nil {
		return nil, err
	}
	return s.repo.Bans(ctx, id)
}

// InviteLimits are how long an invite lasts (0: for ever) and how many people it lets in (0: no limit).
type InviteLimits struct {
	MaxUses   int `json:"max_uses"`
	ExpiresIn int `json:"expires_in"` // seconds
}

// CreateInvite makes an invite link to the community: an admin's. It is revoked when its maker stops being one.
func (s *Service) CreateInvite(ctx context.Context, me, id string, l InviteLimits) (domain.CommunityInvite, error) {
	if _, err := s.may(ctx, me, id, domain.ManageInvites); err != nil {
		return domain.CommunityInvite{}, err
	}
	age := time.Duration(l.ExpiresIn) * time.Second
	if l.MaxUses < 0 || l.MaxUses > MaxInviteUses || l.ExpiresIn < 0 || age > MaxInviteAge {
		return domain.CommunityInvite{}, ErrInviteLimits
	}
	i := domain.CommunityInvite{Code: rand.Text(), CommunityID: id, CreatedBy: me, MaxUses: l.MaxUses}
	if age > 0 {
		at := time.Now().Add(age)
		i.ExpiresAt = &at
	}
	if err := s.repo.CreateCommunityInvite(ctx, i); err != nil {
		return domain.CommunityInvite{}, err
	}
	return s.repo.CommunityInvite(ctx, i.Code)
}

// Invites are the community's that still let people in, for its admins.
func (s *Service) Invites(ctx context.Context, me, id string) ([]domain.CommunityInvite, error) {
	if _, err := s.may(ctx, me, id, domain.ManageInvites); err != nil {
		return nil, err
	}
	return s.repo.CommunityInvites(ctx, id)
}

// RevokeInvite stops an invite: an admin's.
func (s *Service) RevokeInvite(ctx context.Context, me, id, code string) error {
	if _, err := s.may(ctx, me, id, domain.ManageInvites); err != nil {
		return err
	}
	return s.repo.RevokeCommunityInvite(ctx, id, code)
}

// Preview is what an invite link shows before joining, signed out too.
type Preview struct {
	Name    string `json:"name"`
	Members int    `json:"members"`
}

// Preview tells the community an invite leads to, and its size.
func (s *Service) Preview(ctx context.Context, code string) (Preview, error) {
	i, err := s.repo.CommunityInvite(ctx, code)
	if domain.IsKind(err, domain.ErrNotFound) {
		return Preview{}, ErrInvalidInvite
	} else if err != nil {
		return Preview{}, err
	}
	c, err := s.repo.Community(ctx, i.CommunityID)
	if err != nil {
		return Preview{}, err
	}
	n, err := s.repo.CountMembers(ctx, i.CommunityID)
	return Preview{Name: c.Name, Members: n}, err
}

// Join makes me a member through the invite with code. A member already gets the community, the invite not used;
// a banned user is refused. Each user tries up to joinsPerHour invites an hour.
func (s *Service) Join(ctx context.Context, me, code string) (domain.Community, error) {
	i, err := s.repo.CommunityInvite(ctx, code)
	if err == nil {
		if _, err := s.repo.Member(ctx, i.CommunityID, me); err == nil {
			return s.Get(ctx, me, i.CommunityID)
		}
	}
	if wait := s.joins.take(me); wait > 0 {
		e := *ErrRateLimited
		e.Params = map[string]any{"retry_after": int(wait.Seconds()) + 1}
		return domain.Community{}, &e
	}
	if domain.IsKind(err, domain.ErrNotFound) {
		return domain.Community{}, ErrInvalidInvite
	} else if err != nil {
		return domain.Community{}, err
	}
	c, err := s.repo.JoinCommunity(ctx, code, me)
	switch {
	case domain.IsKind(err, domain.ErrNotFound):
		return c, ErrInvalidInvite
	case domain.IsKind(err, domain.ErrForbidden):
		return c, ErrBanned
	case domain.IsKind(err, domain.ErrConflict): // joined meanwhile
		return s.Get(ctx, me, i.CommunityID)
	case err != nil:
		return c, err
	}
	c.Role = domain.RoleMember
	return c, nil
}

// limiter counts each user's tries in a sliding window, in memory: they mean nothing after a restart.
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	now    func() time.Time
	tries  map[string][]time.Time
	sweep  int // past this many users, a new one first drops the users with no try in the window
}

func newLimiter(maxTries int, window time.Duration) *limiter {
	return &limiter{max: maxTries, window: window, now: time.Now, tries: map[string][]time.Time{}, sweep: 10_000}
}

// take counts a try of user's, or returns how long until they may try again.
func (l *limiter) take(user string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if _, ok := l.tries[user]; !ok && len(l.tries) >= l.sweep {
		for u, ts := range l.tries { // a user's tries otherwise only go when they come back
			if now.Sub(ts[len(ts)-1]) >= l.window {
				delete(l.tries, u)
			}
		}
	}
	recent := l.tries[user][:0]
	for _, t := range l.tries[user] {
		if now.Sub(t) < l.window {
			recent = append(recent, t)
		}
	}
	if len(recent) >= l.max {
		l.tries[user] = recent
		return recent[0].Add(l.window).Sub(now)
	}
	l.tries[user] = append(recent, now)
	return 0
}
