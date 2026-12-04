package messages

import (
	"context"
	"slices"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// fakeMembers is who is in community "club", with which role.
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

// fakeChannels are club's text channels "gen", "chat" and "news" and voice channel "voice", and "away", another
// community's.
type fakeChannels struct{ domain.ChannelRepository }

func (fakeChannels) Channel(_ context.Context, id string) (domain.Channel, error) {
	switch id {
	case "gen", "chat", "news":
		return domain.Channel{ID: id, CommunityID: "club", Kind: domain.ChannelText}, nil
	case "voice":
		return domain.Channel{ID: id, CommunityID: "club", Kind: domain.ChannelVoice}, nil
	case "away":
		return domain.Channel{ID: id, CommunityID: "other", Kind: domain.ChannelText}, nil
	}
	return domain.Channel{}, domain.ErrNotFound
}

// fakeMessages keeps messages in memory, in the order sent, with the store's guards: the nonce once per author, edits
// by the author, deletes by the author or whoever del allows.
type fakeMessages struct {
	msgs []domain.Message
	// mayDelete is whether by may delete others' messages, as the store reads the role at the write.
	mayDelete func(by string) bool
	err       error
}

func (f *fakeMessages) find(channel, id string) int {
	return slices.IndexFunc(f.msgs, func(m domain.Message) bool { return m.ID == id && m.ChannelID == channel })
}

func (f *fakeMessages) CreateMessage(_ context.Context, m domain.Message) error {
	if f.err != nil {
		return f.err
	}
	if slices.ContainsFunc(f.msgs, func(o domain.Message) bool { return o.AuthorID == m.AuthorID && o.Nonce == m.Nonce }) {
		return domain.ErrConflict
	}
	m.CreatedAt = time.Now()
	f.msgs = append(f.msgs, m)
	return nil
}

func (f *fakeMessages) Message(_ context.Context, channel, id string) (domain.Message, error) {
	if i := f.find(channel, id); i >= 0 {
		return f.msgs[i], f.err
	}
	return domain.Message{}, domain.ErrNotFound
}

func (f *fakeMessages) MessageByNonce(_ context.Context, author, nonce string) (domain.Message, error) {
	for _, m := range f.msgs {
		if m.AuthorID == author && m.Nonce == nonce {
			return m, f.err
		}
	}
	return domain.Message{}, domain.ErrNotFound
}

func (f *fakeMessages) Messages(_ context.Context, channel, before, after string, limit int) ([]domain.Message, error) {
	var out []domain.Message
	for _, m := range f.msgs {
		if m.ChannelID == channel && m.DeletedAt == nil && (before == "" || m.ID < before) && (after == "" || m.ID > after) {
			out = append(out, m)
		}
	}
	if after != "" {
		return out[:min(limit, len(out))], f.err
	}
	return out[max(0, len(out)-limit):], f.err
}

func (f *fakeMessages) EditMessage(_ context.Context, channel, id, by, body string) error {
	i := f.find(channel, id)
	if i < 0 || f.msgs[i].AuthorID != by || f.msgs[i].DeletedAt != nil {
		return domain.ErrNotFound
	}
	now := time.Now()
	f.msgs[i].Body, f.msgs[i].EditedAt = body, &now
	return f.err
}

func (f *fakeMessages) DeleteMessage(_ context.Context, channel, id, by string) error {
	i := f.find(channel, id)
	if i < 0 || f.msgs[i].DeletedAt != nil || f.msgs[i].AuthorID != by && !f.mayDelete(by) {
		return domain.ErrNotFound
	}
	now := time.Now()
	f.msgs[i].Body, f.msgs[i].DeletedAt = "", &now
	return f.err
}
