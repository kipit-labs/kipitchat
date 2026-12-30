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
	chs   *fakeChannels
}

func (f fakeMembers) Member(_ context.Context, community, user string) (domain.Member, error) {
	if r, ok := f.roles[user]; ok && community == "club" {
		return domain.Member{CommunityID: community, UserID: user, Role: r}, nil
	}
	return domain.Member{}, domain.ErrNotFound
}

func (f fakeMembers) RoomIDs(ctx context.Context, room string) ([]string, error) {
	if room == "club" {
		return []string{"adm", "mem", "own"}, nil
	}
	ms, err := f.chs.ChannelMembers(ctx, room)
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.UserID
	}
	return out, err
}

// fakeChannels keeps channels in memory, in order.
type fakeChannels struct {
	chs []domain.Channel
	// people are who was added to each private channel; "own" and "adm" are in all of them.
	people map[string][]string
	err    error
}

func (f *fakeChannels) in(me string, c domain.Channel) bool {
	return me != "out" && !c.Private || me == "own" || me == "adm" || slices.Contains(f.people[c.ID], me)
}

func (f *fakeChannels) ChannelMembers(_ context.Context, id string) ([]domain.Member, error) {
	var out []domain.Member
	for _, u := range []string{"own", "adm", "mem"} {
		if f.in(u, f.chs[f.find(id)]) {
			out = append(out, domain.Member{UserID: u})
		}
	}
	return out, f.err
}

func (f *fakeChannels) AddToChannel(_ context.Context, id, user, _ string) error {
	f.people[id] = append(f.people[id], user)
	return f.err
}

func (f *fakeChannels) RemoveFromChannel(_ context.Context, id, user, _ string) error {
	i := slices.Index(f.people[id], user)
	if i < 0 {
		return domain.ErrNotFound
	}
	f.people[id] = slices.Delete(f.people[id], i, i+1)
	return f.err
}

func (f *fakeChannels) Channels(_ context.Context, me, community string) ([]domain.Channel, error) {
	var out []domain.Channel
	for i, c := range f.chs {
		if c.CommunityID == community && f.in(me, c) {
			c.Position = i
			out = append(out, c)
		}
	}
	return out, f.err
}

func (f *fakeChannels) find(id string) int {
	return slices.IndexFunc(f.chs, func(c domain.Channel) bool { return c.ID == id })
}

func (f *fakeChannels) Channel(_ context.Context, me, id string) (domain.Channel, error) {
	if i := f.find(id); i >= 0 && f.in(me, f.chs[i]) {
		return f.chs[i], f.err
	}
	return domain.Channel{}, domain.ErrNotFound
}

func (f *fakeChannels) CreateChannel(_ context.Context, c domain.Channel, _ string) (domain.Channel, error) {
	f.chs = append(f.chs, c)
	return c, f.err
}

func (f *fakeChannels) RenameChannel(_ context.Context, id, name, _ string) error {
	f.chs[f.find(id)].Name = name
	return f.err
}

func (f *fakeChannels) DeleteChannel(_ context.Context, id, _ string) error {
	f.chs = slices.Delete(f.chs, f.find(id), f.find(id)+1)
	return f.err
}

func (f *fakeChannels) OrderChannels(_ context.Context, _ string, ids []string, _ string) error {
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
	repo := &fakeChannels{people: map[string][]string{}, chs: []domain.Channel{{ID: "general", CommunityID: "club", Kind: domain.ChannelText, Name: "general"}}}
	roles := map[string]domain.Role{"own": domain.RoleOwner, "adm": domain.RoleAdmin, "mem": domain.RoleMember}
	return NewService(repo, communities.NewService(fakeMembers{roles: roles, chs: repo})), repo
}

// Members see the channels; admins and the owner change them; outsiders are told nothing exists.
func TestChannels(t *testing.T) {
	s, repo := newService()
	if chs, err := s.List(ctx, "mem", "club"); err != nil || len(chs) != 1 {
		t.Fatalf("list = %+v, %v", chs, err)
	}
	_, err := s.List(ctx, "out", "club")
	is(t, "outsider lists", err, domain.ErrNotFound)

	_, err = s.Create(ctx, "out", "club", domain.ChannelText, "x", false)
	is(t, "outsider creates", err, domain.ErrNotFound)
	_, err = s.Create(ctx, "mem", "club", domain.ChannelText, "x", false)
	is(t, "member creates", err, communities.ErrNotAllowed)
	_, err = s.Create(ctx, "adm", "club", "video", "x", false)
	is(t, "kind", err, ErrInvalidKind)
	_, err = s.Create(ctx, "adm", "club", domain.ChannelText, " ", false)
	is(t, "name", err, ErrInvalidName)
	voice, err := s.Create(ctx, "adm", "club", domain.ChannelVoice, " Lounge ", false)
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

// A private channel is not found for a member until an admin adds them, and again once taken out; its owner and admins
// are always in it. Only admins say who is.
func TestPrivateChannel(t *testing.T) {
	s, _ := newService()
	den, err := s.Create(ctx, "adm", "club", domain.ChannelText, "den", true)
	if err != nil || !den.Private {
		t.Fatalf("create = %+v, %v", den, err)
	}
	sees := func(who string, want bool) {
		t.Helper()
		chs, err := s.List(ctx, who, "club")
		if got := slices.ContainsFunc(chs, func(c domain.Channel) bool { return c.ID == den.ID }); got != want || err != nil {
			t.Errorf("%s sees it: %v, %v", who, got, err)
		}
		_, err = s.Members(ctx, who, den.ID)
		if want {
			is(t, who+" reads its members", err, nil)
		} else {
			is(t, who+" reads its members", err, domain.ErrNotFound)
		}
	}
	sees("own", true)
	sees("adm", true)
	sees("mem", false)
	_, err = s.Rename(ctx, "mem", den.ID, "x")
	is(t, "kept out, renames", err, domain.ErrNotFound)
	is(t, "kept out, deletes", s.Delete(ctx, "mem", den.ID), domain.ErrNotFound)
	is(t, "kept out, adds themself", s.Add(ctx, "mem", den.ID, "mem"), domain.ErrNotFound)
	is(t, "outsider adds", s.Add(ctx, "out", den.ID, "mem"), domain.ErrNotFound)

	is(t, "admin adds", s.Add(ctx, "adm", den.ID, "mem"), nil)
	sees("mem", true)
	is(t, "member adds", s.Add(ctx, "mem", den.ID, "out"), communities.ErrNotAllowed)
	is(t, "member removes", s.Remove(ctx, "mem", den.ID, "mem"), communities.ErrNotAllowed)
	is(t, "admin removes", s.Remove(ctx, "own", den.ID, "mem"), nil)
	sees("mem", false)
	is(t, "removes again", s.Remove(ctx, "own", den.ID, "mem"), domain.ErrNotFound)
}

// A new order shows to those whose own channels it moves: one kept out of a private channel isn't told that it moved.
func TestOrderShowsTo(t *testing.T) {
	s, repo := newService()
	repo.chs = append(repo.chs, domain.Channel{ID: "news", CommunityID: "club"}, domain.Channel{ID: "den", CommunityID: "club", Private: true},
		domain.Channel{ID: "attic", CommunityID: "club", Private: true})
	repo.people["den"] = []string{"mem"}
	for _, c := range []struct {
		what string
		ids  []string
		want []string
	}{
		{"nothing moves", []string{"general", "news", "den", "attic"}, nil},
		{"an open one moves", []string{"news", "general", "den", "attic"}, []string{"adm", "mem", "own"}},
		{"a private one they are in", []string{"den", "general", "news", "attic"}, []string{"adm", "mem", "own"}},
		{"a private one they aren't in", []string{"attic", "general", "news", "den"}, []string{"adm", "own"}},
	} {
		got, err := s.OrderShowsTo(ctx, "adm", "club", c.ids)
		slices.Sort(got)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, %v, want %v", c.what, got, err, c.want)
		}
	}
	_, err := s.OrderShowsTo(ctx, "mem", "club", nil)
	is(t, "member", err, communities.ErrNotAllowed)
	repo.err = errors.New("disk full")
	_, err = s.OrderShowsTo(ctx, "adm", "club", []string{"general"})
	is(t, "store fails", err, repo.err)
}
