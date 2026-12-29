package sqlite

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

// isKind fails the test unless err is of kind (nil for none).
func isKind(t *testing.T, what string, err, kind error) {
	t.Helper()
	if kind == nil && err != nil || kind != nil && !domain.IsKind(err, kind) {
		t.Fatalf("%s: err = %v, want %v", what, err, kind)
	}
}

func newUser(t *testing.T, s *Store, name string) string {
	t.Helper()
	u, err := s.CreateUser(context.Background(), domain.User{Account: accounts.Account{Email: name + "@b.c", Name: name, PasswordHash: "h"}})
	if err != nil {
		t.Fatal(err)
	}
	return u.ID
}

// newCommunity makes a community owned by owner, its first channel "general".
func newCommunity(t *testing.T, s *Store, owner string) string {
	t.Helper()
	id := ids.New()
	err := s.CreateCommunity(context.Background(), domain.Community{ID: id, Name: "Club", OwnerID: owner},
		domain.Channel{ID: ids.New(), Kind: domain.ChannelText, Name: "general"})
	isKind(t, "create", err, nil)
	return id
}

// invite makes a live invite of maker's to the community.
func invite(t *testing.T, s *Store, community, maker string, i domain.CommunityInvite) string {
	t.Helper()
	i.Code, i.CommunityID, i.CreatedBy = ids.New(), community, maker
	isKind(t, "invite", s.CreateCommunityInvite(context.Background(), i), nil)
	return i.Code
}

func TestCommunities(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo, cy := newUser(t, s, "Ana"), newUser(t, s, "bo"), newUser(t, s, "Cy")
	club := newCommunity(t, s, ana)
	other := newCommunity(t, s, bo)

	c, err := s.Community(ctx, club)
	if err != nil || c.Name != "Club" || c.OwnerID != ana {
		t.Fatalf("community = %+v, %v", c, err)
	}
	isKind(t, "rename", s.RenameCommunity(ctx, club, "Book club"), nil)
	isKind(t, "rename nothing", s.RenameCommunity(ctx, "nope", "x"), domain.ErrNotFound)
	isKind(t, "read nothing", func() error { _, err := s.Community(ctx, "nope"); return err }(), domain.ErrNotFound)

	// Join bo, then cy, through an invite.
	code := invite(t, s, club, ana, domain.CommunityInvite{})
	for _, u := range []string{cy, bo} {
		if c, err := s.JoinCommunity(ctx, code, u); err != nil || c.ID != club {
			t.Fatalf("join: %+v, %v", c, err)
		}
	}
	mine, err := s.Communities(ctx, bo)
	if err != nil || len(mine) != 2 || mine[0].ID != other || mine[0].Role != domain.RoleOwner || mine[1].Role != domain.RoleMember ||
		mine[1].Name != "Book club" {
		t.Fatalf("bo's communities = %+v, %v", mine, err)
	}
	ms, err := s.Members(ctx, club)
	if err != nil || len(ms) != 3 || ms[0].UserID != ana || ms[1].Name != "bo" || ms[2].Name != "Cy" {
		t.Fatalf("members = %+v, %v", ms, err)
	}
	if n, err := s.CountMembers(ctx, club); err != nil || n != 3 {
		t.Fatalf("count = %d, %v", n, err)
	}
	isKind(t, "not a member", func() error { _, err := s.Member(ctx, other, cy); return err }(), domain.ErrNotFound)

	// Roles: SetRole, RemoveMember and BanUser reach only a member their actor outranks at the time of the write,
	// never the owner.
	isKind(t, "make admin", s.SetRole(ctx, club, bo, domain.RoleAdmin, ana), nil)
	if m, _ := s.Member(ctx, club, bo); m.Role != domain.RoleAdmin {
		t.Fatalf("bo = %+v", m)
	}
	isKind(t, "demote the owner", s.SetRole(ctx, club, ana, domain.RoleMember, bo), domain.ErrNotFound)
	isKind(t, "owner through SetRole", s.SetRole(ctx, club, bo, domain.RoleOwner, ana), domain.ErrInvalid)
	isKind(t, "kick the owner", s.RemoveMember(ctx, club, ana, bo), domain.ErrNotFound)
	isKind(t, "the owner leaves", s.RemoveMember(ctx, club, ana, ana), domain.ErrNotFound)
	isKind(t, "an outsider kicks", s.RemoveMember(ctx, club, cy, "nope"), domain.ErrNotFound)
	isKind(t, "demote bo", s.SetRole(ctx, club, bo, domain.RoleMember, ana), nil)
	// bo, demoted after the use case read him an admin.
	isKind(t, "bo promotes", s.SetRole(ctx, club, cy, domain.RoleAdmin, bo), domain.ErrNotFound)
	isKind(t, "bo kicks", s.RemoveMember(ctx, club, cy, bo), domain.ErrNotFound)
	isKind(t, "bo bans", s.BanUser(ctx, domain.Ban{CommunityID: club, UserID: cy, By: bo}), domain.ErrNotFound)
	if m, err := s.Member(ctx, club, cy); err != nil || m.Role != domain.RoleMember {
		t.Fatalf("cy = %+v, %v", m, err)
	}

	// Handing on: from must be the owner, to a member.
	isKind(t, "hand on from a non-owner", s.HandOn(ctx, club, bo, cy), domain.ErrNotFound)
	isKind(t, "hand on to no member", s.HandOn(ctx, club, ana, "nope"), domain.ErrNotFound)
	isKind(t, "hand on", s.HandOn(ctx, club, ana, cy), nil)
	if c, _ := s.Community(ctx, club); c.OwnerID != cy {
		t.Fatalf("owner = %s", c.OwnerID)
	}
	if m, _ := s.Member(ctx, club, ana); m.Role != domain.RoleAdmin {
		t.Fatalf("former owner = %+v", m)
	}

	isKind(t, "kick", s.RemoveMember(ctx, club, bo, cy), nil)
	isKind(t, "kick again", s.RemoveMember(ctx, club, bo, cy), domain.ErrNotFound)
	isKind(t, "leave", s.RemoveMember(ctx, club, ana, ana), nil)

	// Deleting the community deletes all of it; deleting an owner's account deletes theirs.
	isKind(t, "delete", s.DeleteCommunity(ctx, club), nil)
	if n, err := s.db.NewSelect().Model((*channelRow)(nil)).Where("community_id = ?", club).Count(ctx); err != nil || n != 0 {
		t.Errorf("channels left: %d, %v", n, err)
	}
	isKind(t, "delete again", s.DeleteCommunity(ctx, club), domain.ErrNotFound)
	isKind(t, "delete bo", s.DeleteUser(ctx, bo), nil)
	isKind(t, "bo's community", func() error { _, err := s.Community(ctx, other); return err }(), domain.ErrNotFound)
}

func TestBans(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
	club := newCommunity(t, s, ana)
	code := invite(t, s, club, ana, domain.CommunityInvite{})
	if _, err := s.JoinCommunity(ctx, code, bo); err != nil {
		t.Fatal(err)
	}

	isKind(t, "ban the owner", s.BanUser(ctx, domain.Ban{CommunityID: club, UserID: ana, By: ana}), domain.ErrNotFound)
	isKind(t, "ban no one", s.BanUser(ctx, domain.Ban{CommunityID: club, UserID: "nope", By: ana}), domain.ErrNotFound)
	isKind(t, "ban", s.BanUser(ctx, domain.Ban{CommunityID: club, UserID: bo, By: ana, Reason: "spam"}), nil)
	isKind(t, "banned is out", func() error { _, err := s.Member(ctx, club, bo); return err }(), domain.ErrNotFound)
	isKind(t, "ban again", s.BanUser(ctx, domain.Ban{CommunityID: club, UserID: bo, By: ana, Reason: "flood"}), domain.ErrNotFound)
	bans, err := s.Bans(ctx, club)
	if err != nil || len(bans) != 1 || bans[0].UserID != bo || bans[0].Name != "Bo" || bans[0].Reason != "spam" || bans[0].By != ana {
		t.Fatalf("bans = %+v, %v", bans, err)
	}
	_, err = s.JoinCommunity(ctx, code, bo)
	isKind(t, "join banned", err, domain.ErrForbidden)
	if i, _ := s.CommunityInvite(ctx, code); i.Uses != 1 {
		t.Errorf("a refused join used the invite: %+v", i)
	}

	isKind(t, "unban", s.Unban(ctx, club, bo), nil)
	isKind(t, "unban again", s.Unban(ctx, club, bo), domain.ErrNotFound)
	if _, err := s.JoinCommunity(ctx, code, bo); err != nil {
		t.Fatalf("join once unbanned: %v", err)
	}
}

// An invite lets people in until it is revoked, expires or is used up, and while its maker is an admin; joining
// twice doesn't use it.
func TestCommunityInvites(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo, cy := newUser(t, s, "Ana"), newUser(t, s, "Bo"), newUser(t, s, "Cy")
	club := newCommunity(t, s, ana)
	past, future := time.Now().Add(-time.Minute), time.Now().Add(time.Hour)

	once := invite(t, s, club, ana, domain.CommunityInvite{MaxUses: 1, ExpiresAt: &future})
	expired := invite(t, s, club, ana, domain.CommunityInvite{ExpiresAt: &past})
	revoked := invite(t, s, club, ana, domain.CommunityInvite{})
	isKind(t, "revoke", s.RevokeCommunityInvite(ctx, club, revoked), nil)
	isKind(t, "revoke again", s.RevokeCommunityInvite(ctx, club, revoked), domain.ErrNotFound)
	isKind(t, "revoke another's", s.RevokeCommunityInvite(ctx, "other", once), domain.ErrNotFound)

	live, err := s.CommunityInvites(ctx, club)
	if err != nil || len(live) != 1 || live[0].Code != once || live[0].MaxUses != 1 || live[0].ExpiresAt == nil {
		t.Fatalf("live invites = %+v, %v", live, err)
	}
	for _, code := range []string{expired, revoked, "nope"} {
		_, err := s.JoinCommunity(ctx, code, bo)
		isKind(t, "join "+code, err, domain.ErrNotFound)
	}
	if _, err := s.JoinCommunity(ctx, once, bo); err != nil {
		t.Fatal(err)
	}
	_, err = s.JoinCommunity(ctx, once, cy)
	isKind(t, "used up", err, domain.ErrNotFound)

	// Joining twice is a conflict, the use not counted.
	many := invite(t, s, club, ana, domain.CommunityInvite{MaxUses: 5})
	_, err = s.JoinCommunity(ctx, many, bo)
	isKind(t, "join twice", err, domain.ErrConflict)
	if i, _ := s.CommunityInvite(ctx, many); i.Uses != 0 {
		t.Errorf("uses = %d", i.Uses)
	}

	// An admin's invites die with their admin role, however it goes, and stay dead once they are an admin again.
	for name, lose := range map[string]func(string) error{
		"demoted": func(u string) error { return s.SetRole(ctx, club, u, domain.RoleMember, ana) },
		"kicked":  func(u string) error { return s.RemoveMember(ctx, club, u, ana) },
		"banned":  func(u string) error { return s.BanUser(ctx, domain.Ban{CommunityID: club, UserID: u, By: ana}) },
	} {
		u := newUser(t, s, name)
		_, err := s.JoinCommunity(ctx, many, u)
		isKind(t, name+" joins", err, nil)
		isKind(t, name+" made admin", s.SetRole(ctx, club, u, domain.RoleAdmin, ana), nil)
		code := invite(t, s, club, u, domain.CommunityInvite{})
		_, err = s.JoinCommunity(ctx, code, newUser(t, s, name+" 1"))
		isKind(t, name+"'s invite", err, nil)
		isKind(t, name, lose(u), nil)
		if name == "demoted" {
			isKind(t, "admin again", s.SetRole(ctx, club, u, domain.RoleAdmin, ana), nil)
		}
		_, err = s.JoinCommunity(ctx, code, newUser(t, s, name+" 2"))
		isKind(t, name+"'s invite after", err, domain.ErrNotFound)
	}
	if i, _ := s.CommunityInvite(ctx, many); i.Code != many {
		t.Errorf("ana's invite went too: %+v", i)
	}
}

func TestChannels(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana := newUser(t, s, "Ana")
	club := newCommunity(t, s, ana)
	add := func(kind domain.ChannelKind, name string) domain.Channel {
		c, err := s.CreateChannel(ctx, domain.Channel{ID: ids.New(), CommunityID: club, Kind: kind, Name: name}, ana)
		isKind(t, "create "+name, err, nil)
		return c
	}
	voice, news := add(domain.ChannelVoice, "Lounge"), add(domain.ChannelText, "news")
	if voice.Position != 1 || news.Position != 2 {
		t.Fatalf("positions %d, %d", voice.Position, news.Position)
	}
	_, err := s.CreateChannel(ctx, domain.Channel{ID: ids.New(), CommunityID: "nope", Kind: domain.ChannelText, Name: "x"}, ana)
	isKind(t, "create in no community", err, domain.ErrNotFound)

	chs, _ := s.Channels(ctx, ana, club)
	general := chs[0]
	if len(chs) != 3 || general.Name != "general" || general.Kind != domain.ChannelText || chs[1].ID != voice.ID {
		t.Fatalf("channels = %+v", chs)
	}
	isKind(t, "order", s.OrderChannels(ctx, club, []string{news.ID, general.ID, voice.ID}, ana), nil)
	if chs, _ := s.Channels(ctx, ana, club); chs[0].ID != news.ID || chs[2].ID != voice.ID {
		t.Fatalf("ordered = %+v", chs)
	}
	for _, order := range [][]string{{news.ID, general.ID}, {news.ID, news.ID, voice.ID}, nil} {
		isKind(t, "bad order", s.OrderChannels(ctx, club, order, ana), domain.ErrInvalid)
	}
	bo := newUser(t, s, "Bo")
	otherChs, _ := s.Channels(ctx, bo, newCommunity(t, s, bo))
	for _, foreign := range []string{"x", otherChs[0].ID} {
		isKind(t, "order with "+foreign, s.OrderChannels(ctx, club, []string{news.ID, general.ID, voice.ID, foreign}, ana), domain.ErrNotFound)
	}

	isKind(t, "rename", s.RenameChannel(ctx, news.ID, "announcements", ana), nil)
	if c, err := s.Channel(ctx, ana, news.ID); err != nil || c.Name != "announcements" || c.CommunityID != club {
		t.Fatalf("channel = %+v, %v", c, err)
	}
	isKind(t, "delete", s.DeleteChannel(ctx, news.ID, ana), nil)
	isKind(t, "delete again", s.DeleteChannel(ctx, news.ID, ana), domain.ErrNotFound)
	isKind(t, "rename gone", s.RenameChannel(ctx, news.ID, "x", ana), domain.ErrNotFound)
	isKind(t, "read gone", func() error { _, err := s.Channel(ctx, ana, news.ID); return err }(), domain.ErrNotFound)
}

// Deleting an owner, whichever way, passes their communities to the oldest admin, else the oldest member, and deletes
// one with nobody else in it; a deletion refused passes nothing.
func TestOwnerDeletion(t *testing.T) {
	ctx := context.Background()
	for name, del := range map[string]func(s *Store, ana string) error{
		"own deletion": func(s *Store, ana string) error { return s.DeleteUser(ctx, ana) },
		"leave":        func(s *Store, ana string) error { return s.LeaveUser(ctx, ana) },
		"at kipitid":   func(s *Store, _ string) error { return s.People(idp).DeleteUser(ctx, "sub-ana") },
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			ana, bo, cy, dy := newUser(t, s, "Ana"), newUser(t, s, "Bo"), newUser(t, s, "Cy"), newUser(t, s, "Dy")
			_, err := s.LinkIdentity(ctx, accounts.ExternalIdentity{UserID: ana, Issuer: idp, Subject: "sub-ana"})
			isKind(t, "link", err, nil)
			admins, members, alone := newCommunity(t, s, ana), newCommunity(t, s, ana), newCommunity(t, s, ana)
			for _, j := range []struct{ community, user string }{{admins, bo}, {admins, cy}, {admins, dy}, {members, cy}, {members, bo}} {
				_, err := s.JoinCommunity(ctx, invite(t, s, j.community, ana, domain.CommunityInvite{}), j.user)
				isKind(t, "join", err, nil)
			}
			isKind(t, "admin dy", s.SetRole(ctx, admins, dy, domain.RoleAdmin, ana), nil)
			isKind(t, "admin cy", s.SetRole(ctx, admins, cy, domain.RoleAdmin, ana), nil)

			// A hand-on failing, whichever kind, fails the deletion whole.
			for _, fail := range []string{"BEFORE UPDATE ON members", "BEFORE DELETE ON communities"} {
				_, err := s.db.ExecContext(ctx, "CREATE TRIGGER fail "+fail+" BEGIN SELECT RAISE(ABORT, 'no'); END")
				isKind(t, "trigger", err, nil)
				if err := del(s, ana); err == nil {
					t.Fatalf("deleted despite %s", fail)
				}
				if _, err := s.db.ExecContext(ctx, "DROP TRIGGER fail"); err != nil {
					t.Fatal(err)
				}
				if c, err := s.Community(ctx, admins); err != nil || c.OwnerID != ana {
					t.Fatalf("after %s: %+v, %v", fail, c, err)
				}
			}

			isKind(t, "delete", del(s, ana), nil)
			for community, left := range map[string]int{admins: 3, members: 2} { // cy: the oldest admin, then the oldest member
				c, err := s.Community(ctx, community)
				m, err2 := s.Member(ctx, community, cy)
				n, _ := s.CountMembers(ctx, community)
				if err != nil || err2 != nil || c.OwnerID != cy || m.Role != domain.RoleOwner || n != left {
					t.Errorf("community = %+v, %v; cy = %+v, %v; %d members", c, err, m, err2, n)
				}
			}
			_, err = s.Community(ctx, alone)
			isKind(t, "alone", err, domain.ErrNotFound)
		})
	}

	s := newStore(t)
	ana, err := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "ana@b.c", Name: "Ana", Groups: []string{accounts.GroupAdmin}}})
	isKind(t, "ana", err, nil)
	club := newCommunity(t, s, ana.ID)
	_, err = s.JoinCommunity(ctx, invite(t, s, club, ana.ID, domain.CommunityInvite{}), newUser(t, s, "Bo"))
	isKind(t, "join", err, nil)
	isKind(t, "the last admin", s.DeleteUser(ctx, ana.ID), domain.ErrConflict)
	if c, err := s.Community(ctx, club); err != nil || c.OwnerID != ana.ID {
		t.Errorf("club = %+v, %v", c, err)
	}
}

// Opening the store purges the invites revoked, expired or used up over deadInvitesKept ago, and keeps the others.
func TestPurgeInvites(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana := newUser(t, s, "Ana")
	club := newCommunity(t, s, ana)
	old, recent := now().Add(-deadInvitesKept-time.Hour), now().Add(-time.Hour)
	set := func(code, column string, at time.Time) {
		_, err := s.db.NewUpdate().Model((*communityInviteRow)(nil)).Set(column+" = ?", at).Where("code = ?", code).Exec(ctx)
		isKind(t, "set "+column, err, nil)
	}
	used := func(when time.Time) string {
		code := invite(t, s, club, ana, domain.CommunityInvite{MaxUses: 1})
		_, err := s.JoinCommunity(ctx, code, newUser(t, s, code))
		isKind(t, "use", err, nil)
		set(code, "created_at", when)
		return code
	}
	keep := []string{invite(t, s, club, ana, domain.CommunityInvite{}), invite(t, s, club, ana, domain.CommunityInvite{ExpiresAt: &recent}),
		invite(t, s, club, ana, domain.CommunityInvite{}), used(recent)}
	set(keep[2], "revoked_at", recent)
	invite(t, s, club, ana, domain.CommunityInvite{ExpiresAt: &old})
	set(invite(t, s, club, ana, domain.CommunityInvite{}), "revoked_at", old)
	used(old)

	isKind(t, "purge", s.purgeInvites(ctx), nil)
	var left []string
	err := s.db.NewSelect().Model((*communityInviteRow)(nil)).Column("code").Order("code").Scan(ctx, &left)
	slices.Sort(keep)
	if err != nil || !slices.Equal(left, keep) {
		t.Errorf("left = %v, want %v (%v)", left, keep, err)
	}
}
