package communities

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

var ctx = context.Background()

// is fails the test unless err is want: a coded error, a kind, or nil.
func is(t *testing.T, what string, err, want error) {
	t.Helper()
	var ce *domain.Error
	switch {
	case want == nil && err == nil:
	case want == nil:
		t.Fatalf("%s: err = %v", what, err)
	case errors.As(want, &ce):
		if !errors.Is(err, want) {
			t.Fatalf("%s: err = %v, want %v", what, err, want)
		}
	case !domain.IsKind(err, want):
		t.Fatalf("%s: err = %v, want %v", what, err, want)
	}
}

// club is a community with its owner, an admin and a member; "out" is in none.
func club(t *testing.T) (*Service, *fakeRepo, string) {
	t.Helper()
	repo := newRepo()
	s := NewService(repo)
	c, err := s.Create(ctx, "own", "  Club ")
	if err != nil || c.Name != "Club" || c.OwnerID != "own" || c.Role != domain.RoleOwner || len(repo.channels) != 1 ||
		repo.channels[0].Name != "general" || repo.channels[0].Kind != domain.ChannelText || repo.channels[0].CommunityID != c.ID {
		t.Fatalf("create = %+v, %v, %+v", c, err, repo.channels)
	}
	i, err := s.CreateInvite(ctx, "own", c.ID, InviteLimits{})
	is(t, "invite", err, nil)
	for _, u := range []string{"adm", "mem"} {
		_, err := s.Join(ctx, u, i.Code)
		is(t, "join "+u, err, nil)
	}
	is(t, "make adm admin", s.SetRole(ctx, "own", c.ID, "adm", domain.RoleAdmin), nil)
	return s, repo, c.ID
}

func TestCreateAndRead(t *testing.T) {
	s, repo, id := club(t)
	for _, name := range []string{"", "   ", strings.Repeat("é", MaxName+1)} {
		_, err := s.Create(ctx, "own", name)
		is(t, "name "+name, err, ErrInvalidName)
	}
	if _, err := s.Create(ctx, "own", strings.Repeat("é", MaxName)); err != nil {
		t.Fatalf("longest name: %v", err)
	}
	repo.err = errors.New("disk full")
	_, err := s.Create(ctx, "own", "x")
	is(t, "store fails", err, repo.err)
	repo.err = nil

	c, err := s.Get(ctx, "mem", id)
	if err != nil || c.Role != domain.RoleMember || c.Name != "Club" {
		t.Fatalf("get = %+v, %v", c, err)
	}
	_, err = s.Get(ctx, "out", id)
	is(t, "outsider reads", err, domain.ErrNotFound)
	if ms, err := s.Members(ctx, "mem", id); err != nil || len(ms) != 3 {
		t.Fatalf("members = %+v, %v", ms, err)
	}
	_, err = s.Members(ctx, "out", id)
	is(t, "outsider lists members", err, domain.ErrNotFound)
	if ids, err := s.Audience(ctx, id); err != nil || len(ids) != 3 || slices.Contains(ids, "out") {
		t.Fatalf("audience = %v, %v", ids, err)
	}
	if cs, err := s.List(ctx, "adm"); err != nil || len(cs) != 1 || cs[0].Role != domain.RoleAdmin {
		t.Fatalf("list = %+v, %v", cs, err)
	}
}

// Renaming is the admins', deleting the owner's; an outsider is told nothing exists.
func TestRenameAndDelete(t *testing.T) {
	s, _, id := club(t)
	_, err := s.Rename(ctx, "out", id, "X")
	is(t, "outsider renames", err, domain.ErrNotFound)
	_, err = s.Rename(ctx, "mem", id, "X")
	is(t, "member renames", err, ErrNotAllowed)
	_, err = s.Rename(ctx, "adm", id, "")
	is(t, "empty name", err, ErrInvalidName)
	if c, err := s.Rename(ctx, "adm", id, " Book club "); err != nil || c.Name != "Book club" || c.Role != domain.RoleAdmin {
		t.Fatalf("rename = %+v, %v", c, err)
	}

	is(t, "outsider deletes", s.Delete(ctx, "out", id), domain.ErrNotFound)
	is(t, "member deletes", s.Delete(ctx, "mem", id), ErrNotAllowed)
	is(t, "admin deletes", s.Delete(ctx, "adm", id), ErrNotAllowed)
	is(t, "owner deletes", s.Delete(ctx, "own", id), nil)
	_, err = s.Get(ctx, "own", id)
	is(t, "deleted", err, domain.ErrNotFound)
}

// Kicking takes someone you outrank; the owner is no one's to kick, and leaves only by handing on.
func TestRemove(t *testing.T) {
	s, repo, id := club(t)
	is(t, "outsider kicks", s.Remove(ctx, "out", id, "mem"), domain.ErrNotFound)
	is(t, "member kicks", s.Remove(ctx, "mem", id, "adm"), ErrNotAllowed)
	is(t, "admin kicks the owner", s.Remove(ctx, "adm", id, "own"), ErrNotAllowed)
	is(t, "admin kicks no member", s.Remove(ctx, "adm", id, "out"), domain.ErrNotFound)
	is(t, "owner leaves", s.Remove(ctx, "own", id, "own"), ErrOwnerCannotLeave)
	is(t, "outsider leaves", s.Remove(ctx, "out", id, "out"), domain.ErrNotFound)
	is(t, "admin kicks a member", s.Remove(ctx, "adm", id, "mem"), nil)
	is(t, "kicked reads", func() error { _, err := s.Get(ctx, "mem", id); return err }(), domain.ErrNotFound)
	is(t, "owner kicks the admin", s.Remove(ctx, "own", id, "adm"), nil)

	// A kicked member joins again with an invite.
	i, _ := s.CreateInvite(ctx, "own", id, InviteLimits{})
	_, err := s.Join(ctx, "mem", i.Code)
	is(t, "kicked rejoins", err, nil)
	is(t, "member leaves", s.Remove(ctx, "mem", id, "mem"), nil)
	if len(repo.members[id]) != 1 {
		t.Fatalf("members left: %+v", repo.members[id])
	}
}

// No one gives a role above their own, nor sets the role of someone they don't outrank; the owner hands on.
func TestSetRole(t *testing.T) {
	s, repo, id := club(t)
	is(t, "unknown role", s.SetRole(ctx, "own", id, "mem", "root"), ErrInvalidRole)
	is(t, "outsider", s.SetRole(ctx, "out", id, "mem", domain.RoleAdmin), domain.ErrNotFound)
	is(t, "member promotes themself", s.SetRole(ctx, "mem", id, "mem", domain.RoleAdmin), ErrNotAllowed)
	is(t, "admin promotes themself", s.SetRole(ctx, "adm", id, "adm", domain.RoleOwner), accounts.ErrSelf)
	is(t, "admin makes someone owner", s.SetRole(ctx, "adm", id, "mem", domain.RoleOwner), ErrNotAllowed)
	is(t, "admin demotes the owner", s.SetRole(ctx, "adm", id, "own", domain.RoleMember), ErrNotAllowed)
	is(t, "admin sets no member", s.SetRole(ctx, "adm", id, "out", domain.RoleMember), domain.ErrNotFound)
	is(t, "admin promotes a member", s.SetRole(ctx, "adm", id, "mem", domain.RoleAdmin), nil)
	is(t, "admin demotes an admin", s.SetRole(ctx, "adm", id, "mem", domain.RoleMember), ErrNotAllowed)
	is(t, "owner demotes an admin", s.SetRole(ctx, "own", id, "mem", domain.RoleMember), nil)

	is(t, "owner hands on", s.SetRole(ctx, "own", id, "mem", domain.RoleOwner), nil)
	if c := repo.communities[id]; c.OwnerID != "mem" {
		t.Fatalf("owner = %s", c.OwnerID)
	}
	for user, want := range map[string]domain.Role{"own": domain.RoleAdmin, "mem": domain.RoleOwner} {
		if m, _ := s.Member(ctx, user, id); m.Role != want {
			t.Errorf("%s is %s, want %s", user, m.Role, want)
		}
	}
	is(t, "former owner deletes", s.Delete(ctx, "own", id), ErrNotAllowed)
	is(t, "former owner leaves", s.Remove(ctx, "own", id, "own"), nil)
}

func TestBan(t *testing.T) {
	s, _, id := club(t)
	is(t, "outsider bans", s.Ban(ctx, "out", id, "mem", ""), domain.ErrNotFound)
	is(t, "member bans", s.Ban(ctx, "mem", id, "adm", ""), ErrNotAllowed)
	is(t, "admin bans the owner", s.Ban(ctx, "adm", id, "own", ""), ErrNotAllowed)
	is(t, "admin bans themself", s.Ban(ctx, "adm", id, "adm", ""), accounts.ErrSelf)
	is(t, "long reason", s.Ban(ctx, "adm", id, "mem", strings.Repeat("a", accounts.MaxBanReason+1)), accounts.ErrReasonTooLong)
	is(t, "admin bans a member", s.Ban(ctx, "adm", id, "mem", " spam "), nil)
	is(t, "admin bans an outsider", s.Ban(ctx, "adm", id, "out", ""), domain.ErrNotFound)
	_, err := s.Bans(ctx, "mem", id)
	is(t, "banned lists bans", err, domain.ErrNotFound)
	bans, err := s.Bans(ctx, "adm", id)
	if err != nil || len(bans) != 1 {
		t.Fatalf("bans = %+v, %v", bans, err)
	}

	// Banned, no invite lets them in.
	i, _ := s.CreateInvite(ctx, "own", id, InviteLimits{})
	_, err = s.Join(ctx, "mem", i.Code)
	is(t, "banned joins", err, ErrBanned)
	is(t, "member unbans", s.Unban(ctx, "mem", id, "out"), domain.ErrNotFound)
	is(t, "admin unbans", s.Unban(ctx, "adm", id, "mem"), nil)
	is(t, "unban twice", s.Unban(ctx, "adm", id, "mem"), domain.ErrNotFound)
	_, err = s.Join(ctx, "mem", i.Code)
	is(t, "unbanned joins", err, nil)
}

func TestInvites(t *testing.T) {
	s, repo, id := club(t)
	for _, l := range []InviteLimits{{MaxUses: -1}, {MaxUses: MaxInviteUses + 1}, {ExpiresIn: -1}, {ExpiresIn: int(MaxInviteAge.Seconds()) + 1}} {
		_, err := s.CreateInvite(ctx, "adm", id, l)
		is(t, "limits", err, ErrInviteLimits)
	}
	_, err := s.CreateInvite(ctx, "mem", id, InviteLimits{})
	is(t, "member invites", err, ErrNotAllowed)
	_, err = s.CreateInvite(ctx, "out", id, InviteLimits{})
	is(t, "outsider invites", err, domain.ErrNotFound)
	i, err := s.CreateInvite(ctx, "adm", id, InviteLimits{MaxUses: 2, ExpiresIn: 3600})
	if err != nil || i.MaxUses != 2 || i.ExpiresAt == nil || time.Until(*i.ExpiresAt) < 59*time.Minute || len(i.Code) < 20 || i.CreatedBy != "adm" {
		t.Fatalf("invite = %+v, %v", i, err)
	}
	_, err = s.Invites(ctx, "mem", id)
	is(t, "member lists invites", err, ErrNotAllowed)
	if is, err := s.Invites(ctx, "adm", id); err != nil || len(is) != 2 {
		t.Fatalf("invites = %+v, %v", is, err)
	}

	// Signed out, the link tells the community and its size.
	p, err := s.Preview(ctx, "", i.Code)
	if err != nil || p.Name != "Club" || p.Members != 3 {
		t.Fatalf("preview = %+v, %v", p, err)
	}
	if p, err := s.Preview(ctx, "mem", i.Code); err != nil || p.CommunityID != id {
		t.Fatalf("a member's preview = %+v, %v", p, err)
	}
	if p, err := s.Preview(ctx, "out", i.Code); err != nil || p.CommunityID != "" {
		t.Fatalf("an outsider's preview = %+v, %v", p, err)
	}
	_, err = s.Preview(ctx, "", "nope")
	is(t, "preview no invite", err, ErrInvalidInvite)

	// Joining twice gives the community, the use not counted; a used-up invite lets no one else in.
	if c, err := s.Join(ctx, "out", i.Code); err != nil || c.ID != id || c.Role != domain.RoleMember {
		t.Fatalf("join = %+v, %v", c, err)
	}
	if c, err := s.Join(ctx, "out", i.Code); err != nil || c.ID != id || c.Role != domain.RoleMember {
		t.Fatalf("join twice = %+v, %v", c, err)
	}
	_, err = s.Join(ctx, "new", i.Code)
	is(t, "last use", err, nil)
	_, err = s.Join(ctx, "newer", i.Code)
	is(t, "used up", err, ErrInvalidInvite)

	is(t, "member revokes", s.RevokeInvite(ctx, "mem", id, i.Code), ErrNotAllowed)
	j, _ := s.CreateInvite(ctx, "adm", id, InviteLimits{})
	is(t, "admin revokes", s.RevokeInvite(ctx, "adm", id, j.Code), nil)
	_, err = s.Join(ctx, "newer", j.Code)
	is(t, "revoked", err, ErrInvalidInvite)
	_, err = s.Preview(ctx, "", j.Code)
	is(t, "preview revoked", err, ErrInvalidInvite)

	k, _ := s.CreateInvite(ctx, "adm", id, InviteLimits{})
	repo.err = errors.New("disk full")
	_, err = s.Preview(ctx, "", k.Code)
	is(t, "store fails", err, repo.err)
}

// Each user tries up to 10 invites an hour, good or bad; joining a community you're in doesn't count.
func TestJoinRateLimited(t *testing.T) {
	s, _, id := club(t)
	at := time.Now()
	s.joins.Now = func() time.Time { return at }
	for range joinsPerHour {
		_, err := s.Join(ctx, "out", "guess")
		is(t, "guess", err, ErrInvalidInvite)
	}
	i, _ := s.CreateInvite(ctx, "own", id, InviteLimits{})
	_, err := s.Join(ctx, "out", i.Code)
	var ce *domain.Error
	if !errors.As(err, &ce) || ce.Code != "rate_limited" || ce.Params["retry_after"] != 3601 {
		t.Fatalf("11th try: %v %+v", err, ce)
	}
	_, err = s.Join(ctx, "mem", i.Code)
	is(t, "someone else", err, nil)
	at = at.Add(time.Hour)
	_, err = s.Join(ctx, "out", i.Code)
	is(t, "an hour later", err, nil)
	at = at.Add(-30 * time.Minute) // a member already, limited or not
	for range joinsPerHour + 1 {
		_, err = s.Join(ctx, "out", i.Code)
		is(t, "member again", err, nil)
	}
}

// A member sets what the community pushes them, and sees it on the community; outsiders get not found.
func TestSetNotify(t *testing.T) {
	s, _, id := club(t)
	is(t, "set", s.SetNotify(ctx, "mem", id, domain.NotifyAll), nil)
	if c, err := s.Get(ctx, "mem", id); err != nil || c.Notify != domain.NotifyAll {
		t.Errorf("community = %+v, %v", c, err)
	}
	is(t, "an outsider", s.SetNotify(ctx, "out", id, domain.NotifyNone), domain.ErrNotFound)
	for _, l := range []domain.NotifyLevel{"", "loud", "ALL"} {
		is(t, "level "+string(l), s.SetNotify(ctx, "mem", id, l), domain.ErrInvalidNotify)
	}
}
