package channels

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
)

var ctx = context.Background()

// fakeMembers is who is in community "club", with which role: what the channels ask the communities' Service.
type fakeMembers struct {
	domain.CommunityRepository
	roles map[string]domain.Role
}

func (f fakeMembers) Member(_ context.Context, community, user string) (domain.Member, error) {
	if r, ok := f.roles[user]; ok && community == "club" {
		return domain.Member{CommunityID: community, UserID: user, Role: r}, nil
	}
	return domain.Member{}, domain.ErrNotFound
}

// fakeChannels keeps channels in memory, in order.
type fakeChannels struct {
	chs []domain.Channel
	err error
}

func (f *fakeChannels) Channels(_ context.Context, community string) ([]domain.Channel, error) {
	var out []domain.Channel
	for i, c := range f.chs {
		if c.CommunityID == community {
			c.Position = i
			out = append(out, c)
		}
	}
	return out, f.err
}

func (f *fakeChannels) find(id string) int {
	return slices.IndexFunc(f.chs, func(c domain.Channel) bool { return c.ID == id })
}

func (f *fakeChannels) Channel(_ context.Context, id string) (domain.Channel, error) {
	if i := f.find(id); i >= 0 {
		return f.chs[i], f.err
	}
	return domain.Channel{}, domain.ErrNotFound
}

func (f *fakeChannels) CreateChannel(_ context.Context, c domain.Channel) (domain.Channel, error) {
	f.chs = append(f.chs, c)
	return c, f.err
}

func (f *fakeChannels) RenameChannel(_ context.Context, id, name string) error {
	f.chs[f.find(id)].Name = name
	return f.err
}

func (f *fakeChannels) DeleteChannel(_ context.Context, id string) error {
	f.chs = slices.Delete(f.chs, f.find(id), f.find(id)+1)
	return f.err
}

func (f *fakeChannels) OrderChannels(_ context.Context, _ string, ids []string) error {
	if len(ids) != len(f.chs) {
		return domain.ErrInvalid
	}
	out := make([]domain.Channel, len(ids))
	for i, id := range ids {
		if f.find(id) < 0 {
			return domain.ErrNotFound
		}
		out[i] = f.chs[f.find(id)]
	}
	f.chs = out
	return f.err
}

func is(t *testing.T, what string, err, want error) {
	t.Helper()
	if want == nil && err != nil || want != nil && !errors.Is(err, want) && !domain.IsKind(err, want) {
		t.Fatalf("%s: err = %v, want %v", what, err, want)
	}
}

func newService() (*Service, *fakeChannels) {
	repo := &fakeChannels{chs: []domain.Channel{{ID: "general", CommunityID: "club", Kind: domain.ChannelText, Name: "general"}}}
	roles := map[string]domain.Role{"own": domain.RoleOwner, "adm": domain.RoleAdmin, "mem": domain.RoleMember}
	return NewService(repo, communities.NewService(fakeMembers{roles: roles})), repo
}

// Members see the channels; admins and the owner change them; outsiders are told nothing exists.
func TestChannels(t *testing.T) {
	s, repo := newService()
	if chs, err := s.List(ctx, "mem", "club"); err != nil || len(chs) != 1 {
		t.Fatalf("list = %+v, %v", chs, err)
	}
	_, err := s.List(ctx, "out", "club")
	is(t, "outsider lists", err, domain.ErrNotFound)

	_, err = s.Create(ctx, "out", "club", domain.ChannelText, "x")
	is(t, "outsider creates", err, domain.ErrNotFound)
	_, err = s.Create(ctx, "mem", "club", domain.ChannelText, "x")
	is(t, "member creates", err, communities.ErrNotAllowed)
	_, err = s.Create(ctx, "adm", "club", "video", "x")
	is(t, "kind", err, ErrInvalidKind)
	_, err = s.Create(ctx, "adm", "club", domain.ChannelText, " ")
	is(t, "name", err, ErrInvalidName)
	voice, err := s.Create(ctx, "adm", "club", domain.ChannelVoice, " Lounge ")
	if err != nil || voice.Name != "Lounge" || voice.Kind != domain.ChannelVoice || voice.CommunityID != "club" || voice.ID == "" {
		t.Fatalf("create = %+v, %v", voice, err)
	}

	_, err = s.Rename(ctx, "mem", voice.ID, "x")
	is(t, "member renames", err, communities.ErrNotAllowed)
	_, err = s.Rename(ctx, "adm", "nope", "x")
	is(t, "rename no channel", err, domain.ErrNotFound)
	_, err = s.Rename(ctx, "own", voice.ID, "")
	is(t, "rename empty", err, ErrInvalidName)
	if c, err := s.Rename(ctx, "own", voice.ID, "Hall"); err != nil || c.Name != "Hall" {
		t.Fatalf("rename = %+v, %v", c, err)
	}

	_, err = s.Order(ctx, "mem", "club", []string{voice.ID, "general"})
	is(t, "member orders", err, communities.ErrNotAllowed)
	_, err = s.Order(ctx, "adm", "club", []string{voice.ID})
	is(t, "partial order", err, ErrInvalidOrder)
	if chs, err := s.Order(ctx, "adm", "club", []string{voice.ID, "general"}); err != nil || chs[0].ID != voice.ID {
		t.Fatalf("order = %+v, %v", chs, err)
	}

	is(t, "outsider deletes", s.Delete(ctx, "out", voice.ID), domain.ErrNotFound)
	is(t, "member deletes", s.Delete(ctx, "mem", voice.ID), communities.ErrNotAllowed)
	is(t, "admin deletes", s.Delete(ctx, "adm", voice.ID), nil)

	repo.err = errors.New("disk full")
	_, err = s.Order(ctx, "adm", "club", []string{"general"})
	is(t, "store fails", err, repo.err)
}
