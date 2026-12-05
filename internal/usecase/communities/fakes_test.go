package communities

import (
	"context"
	"slices"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// fakeRepo keeps communities in memory, with the store's guards: SetRole, RemoveMember and BanUser only reach a member
// the actor outranks now. Invites let people in until revoked or used up (expiry and their maker's role are the store's tests).
type fakeRepo struct {
	communities map[string]domain.Community
	members     map[string][]domain.Member // by community, in join order
	bans        map[[2]string]domain.Ban
	invites     map[string]domain.CommunityInvite
	channels    []domain.Channel
	err         error // every call fails with it, when set
}

func newRepo() *fakeRepo {
	return &fakeRepo{communities: map[string]domain.Community{}, members: map[string][]domain.Member{},
		bans: map[[2]string]domain.Ban{}, invites: map[string]domain.CommunityInvite{}}
}

func (f *fakeRepo) CreateCommunity(_ context.Context, c domain.Community, first domain.Channel) error {
	if f.err != nil {
		return f.err
	}
	c.Role = ""
	f.communities[c.ID] = c
	f.members[c.ID] = []domain.Member{{CommunityID: c.ID, UserID: c.OwnerID, Role: domain.RoleOwner}}
	f.channels = append(f.channels, first)
	return nil
}

func (f *fakeRepo) Communities(_ context.Context, user string) ([]domain.Community, error) {
	var out []domain.Community
	for id, ms := range f.members {
		if i := slices.IndexFunc(ms, func(m domain.Member) bool { return m.UserID == user }); i >= 0 {
			c := f.communities[id]
			c.Role = ms[i].Role
			out = append(out, c)
		}
	}
	return out, f.err
}

func (f *fakeRepo) Community(_ context.Context, id string) (domain.Community, error) {
	c, ok := f.communities[id]
	if !ok {
		return c, domain.ErrNotFound
	}
	return c, f.err
}

func (f *fakeRepo) RenameCommunity(_ context.Context, id, name string) error {
	c := f.communities[id]
	c.Name = name
	f.communities[id] = c
	return f.err
}

func (f *fakeRepo) DeleteCommunity(_ context.Context, id string) error {
	delete(f.communities, id)
	delete(f.members, id)
	return f.err
}

func (f *fakeRepo) index(community, user string) int {
	return slices.IndexFunc(f.members[community], func(m domain.Member) bool { return m.UserID == user })
}

// role is user's in the community, "" for none.
func (f *fakeRepo) role(community, user string) domain.Role {
	if i := f.index(community, user); i >= 0 {
		return f.members[community][i].Role
	}
	return ""
}

// outranks is the store's check in the write: by outranks user, both members, now.
func (f *fakeRepo) outranks(community, by, user string) bool {
	return f.role(community, by) != "" && f.role(community, user) != "" && domain.Outranks(f.role(community, by), f.role(community, user))
}

func (f *fakeRepo) Member(_ context.Context, community, user string) (domain.Member, error) {
	if f.err != nil {
		return domain.Member{}, f.err
	}
	i := f.index(community, user)
	if i < 0 {
		return domain.Member{}, domain.ErrNotFound
	}
	return f.members[community][i], nil
}

func (f *fakeRepo) Members(_ context.Context, community string) ([]domain.Member, error) {
	return f.members[community], f.err
}

func (f *fakeRepo) CountMembers(_ context.Context, community string) (int, error) {
	return len(f.members[community]), f.err
}

func (f *fakeRepo) RemoveMember(_ context.Context, community, user, by string) error {
	i := f.index(community, user)
	if i < 0 || f.members[community][i].Role == domain.RoleOwner || by != user && !f.outranks(community, by, user) {
		return domain.ErrNotFound
	}
	f.members[community] = slices.Delete(f.members[community], i, i+1)
	return f.err
}

func (f *fakeRepo) SetRole(_ context.Context, community, user string, role domain.Role, by string) error {
	i := f.index(community, user)
	if i < 0 || !f.outranks(community, by, user) || role == domain.RoleOwner {
		return domain.ErrNotFound
	}
	f.members[community][i].Role = role
	return f.err
}

func (f *fakeRepo) HandOn(_ context.Context, community, from, to string) error {
	i, j := f.index(community, from), f.index(community, to)
	if i < 0 || j < 0 || f.members[community][i].Role != domain.RoleOwner {
		return domain.ErrNotFound
	}
	f.members[community][i].Role, f.members[community][j].Role = domain.RoleAdmin, domain.RoleOwner
	c := f.communities[community]
	c.OwnerID = to
	f.communities[community] = c
	return f.err
}

func (f *fakeRepo) BanUser(_ context.Context, b domain.Ban) error {
	i := f.index(b.CommunityID, b.UserID)
	if i < 0 || !f.outranks(b.CommunityID, b.By, b.UserID) {
		return domain.ErrNotFound
	}
	f.members[b.CommunityID] = slices.Delete(f.members[b.CommunityID], i, i+1)
	f.bans[[2]string{b.CommunityID, b.UserID}] = b
	return f.err
}

func (f *fakeRepo) Unban(_ context.Context, community, user string) error {
	if _, ok := f.bans[[2]string{community, user}]; !ok {
		return domain.ErrNotFound
	}
	delete(f.bans, [2]string{community, user})
	return f.err
}

func (f *fakeRepo) Bans(_ context.Context, community string) ([]domain.Ban, error) {
	var out []domain.Ban
	for k, b := range f.bans {
		if k[0] == community {
			out = append(out, b)
		}
	}
	return out, f.err
}

func (f *fakeRepo) CreateCommunityInvite(_ context.Context, i domain.CommunityInvite) error {
	f.invites[i.Code] = i
	return f.err
}

func (f *fakeRepo) CommunityInvite(_ context.Context, code string) (domain.CommunityInvite, error) {
	i, ok := f.invites[code]
	if !ok || i.RevokedAt != nil || i.MaxUses > 0 && i.Uses >= i.MaxUses {
		return domain.CommunityInvite{}, domain.ErrNotFound
	}
	return i, f.err
}

func (f *fakeRepo) CommunityInvites(_ context.Context, community string) ([]domain.CommunityInvite, error) {
	var out []domain.CommunityInvite
	for _, i := range f.invites {
		if i.CommunityID == community {
			out = append(out, i)
		}
	}
	return out, f.err
}

func (f *fakeRepo) RevokeCommunityInvite(_ context.Context, community, code string) error {
	i, ok := f.invites[code]
	if !ok || i.CommunityID != community {
		return domain.ErrNotFound
	}
	delete(f.invites, code)
	return f.err
}

func (f *fakeRepo) JoinCommunity(ctx context.Context, code, user string) (domain.Community, error) {
	i, err := f.CommunityInvite(ctx, code)
	if err != nil {
		return domain.Community{}, err
	}
	if _, banned := f.bans[[2]string{i.CommunityID, user}]; banned {
		return domain.Community{}, domain.ErrForbidden
	}
	if f.index(i.CommunityID, user) >= 0 {
		return domain.Community{}, domain.ErrConflict
	}
	i.Uses++
	f.invites[code] = i
	f.members[i.CommunityID] = append(f.members[i.CommunityID], domain.Member{CommunityID: i.CommunityID, UserID: user, Role: domain.RoleMember})
	return f.communities[i.CommunityID], f.err
}

func (f *fakeRepo) MemberIDs(_ context.Context, community string) ([]string, error) {
	var ids []string
	for _, m := range f.members[community] {
		ids = append(ids, m.UserID)
	}
	return ids, f.err
}

func (f *fakeRepo) SetCommunityNotify(_ context.Context, community, user string, level domain.NotifyLevel) error {
	i := f.index(community, user)
	if i < 0 {
		return domain.ErrNotFound
	}
	f.members[community][i].Notify = level
	return f.err
}
