package messages

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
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

// names are the members' names: their id, but adm's.
var names = map[string]string{"adm": "Ada Min."}

func (f fakeMembers) Members(_ context.Context, community string) ([]domain.Member, error) {
	var out []domain.Member
	for id, r := range f.roles {
		out = append(out, domain.Member{CommunityID: community, UserID: id, Role: r, Name: cmp.Or(names[id], id)})
	}
	slices.SortFunc(out, func(a, b domain.Member) int { return strings.Compare(a.UserID, b.UserID) })
	return out, nil
}

// fakeChannels are club's text channels "gen", "chat" and "news" and voice channel "voice", and "away", another
// community's. "dm" and "ex" are mem's private conversations (fakeDirects).
type fakeChannels struct{ domain.ChannelRepository }

func (fakeChannels) Channel(_ context.Context, me, id string) (domain.Channel, error) {
	switch id {
	case "den": // private: adm's and own's
		if me == "adm" || me == "own" {
			return domain.Channel{ID: id, CommunityID: "club", Kind: domain.ChannelText, Private: true}, nil
		}
	case "gen", "chat", "news":
		return domain.Channel{ID: id, CommunityID: "club", Kind: domain.ChannelText}, nil
	case "voice":
		return domain.Channel{ID: id, CommunityID: "club", Kind: domain.ChannelVoice}, nil
	case "away":
		return domain.Channel{ID: id, CommunityID: "other", Kind: domain.ChannelText}, nil
	case "dm", "ex":
		return domain.Channel{ID: id, Kind: domain.ChannelText}, nil
	}
	return domain.Channel{}, domain.ErrNotFound
}

// fakeDirects are mem's and pal's conversation "dm", and "ex", mem's with own, friends no more.
type fakeDirects struct{ domain.DirectRepository }

func (fakeDirects) Direct(_ context.Context, me, channel string) (domain.Direct, error) {
	for _, d := range []struct {
		channel, a, b string
		friends       bool
	}{{"dm", "mem", "pal", true}, {"ex", "mem", "own", false}} {
		switch {
		case channel != d.channel:
		case me == d.a:
			return domain.Direct{ChannelID: channel, UserID: d.b, Friends: d.friends}, nil
		case me == d.b:
			return domain.Direct{ChannelID: channel, UserID: d.a, Friends: d.friends}, nil
		}
	}
	return domain.Direct{}, domain.ErrNotFound
}

// fakeMessages keeps messages in memory, in the order sent, with the store's guards: the nonce once per author and channel, edits
// by the author, deletes by the author or whoever del allows.
type fakeMessages struct {
	msgs []domain.Message
	// mentions are who each message mentions, by its id.
	mentions map[string][]string
	// mayDelete is whether by may delete others' messages, as the store reads the role at the write.
	mayDelete func(by string) bool
	err       error
}

func (f *fakeMessages) find(channel, id string) int {
	return slices.IndexFunc(f.msgs, func(m domain.Message) bool { return m.ID == id && m.ChannelID == channel })
}

func (f *fakeMessages) CreateMessage(_ context.Context, m domain.Message, mentioned []string) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	if slices.ContainsFunc(f.msgs, func(o domain.Message) bool {
		return o.AuthorID == m.AuthorID && o.ChannelID == m.ChannelID && o.Nonce == m.Nonce
	}) {
		return nil, domain.ErrConflict
	}
	m.CreatedAt = time.Now()
	f.msgs = append(f.msgs, m)
	f.mention(m.ID, mentioned)
	return mentioned, nil
}

func (f *fakeMessages) mention(id string, users []string) {
	if f.mentions == nil {
		f.mentions = map[string][]string{}
	}
	f.mentions[id] = users
}

// diff is what is in a and not in b.
func diff(a, b []string) []string {
	var out []string
	for _, x := range a {
		if !slices.Contains(b, x) {
			out = append(out, x)
		}
	}
	return out
}

func (f *fakeMessages) Message(_ context.Context, _, channel, id string) (domain.Message, error) {
	if i := f.find(channel, id); i >= 0 {
		return f.msgs[i], f.err
	}
	return domain.Message{}, domain.ErrNotFound
}

func (f *fakeMessages) SavedMessage(ctx context.Context, channel, id string) (domain.Message, error) {
	m, err := f.Message(ctx, "", channel, id)
	if err == nil && m.DeletedAt != nil {
		return domain.Message{}, domain.ErrNotFound
	}
	return m, err
}

func (f *fakeMessages) MessageByNonce(_ context.Context, author, channel, nonce string) (domain.Message, error) {
	for _, m := range f.msgs {
		if m.AuthorID == author && m.ChannelID == channel && m.Nonce == nonce {
			return m, f.err
		}
	}
	return domain.Message{}, domain.ErrNotFound
}

func (f *fakeMessages) Messages(_ context.Context, _, channel, before, after string, limit int) ([]domain.Message, error) {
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

// SearchMessages records what was asked, "me room q before limit", as a message's body.
func (f *fakeMessages) SearchMessages(_ context.Context, me, room, q, before string, limit int) ([]domain.Message, error) {
	return []domain.Message{{Body: fmt.Sprintf("%s %s %s %s %d", me, room, q, before, limit)}}, f.err
}

func (f *fakeMessages) EditMessage(_ context.Context, channel, id, by, body string, mentioned []string) (added, removed []string, err error) {
	i := f.find(channel, id)
	if i < 0 || f.msgs[i].AuthorID != by || f.msgs[i].DeletedAt != nil {
		return nil, nil, domain.ErrNotFound
	}
	now := time.Now()
	f.msgs[i].Body, f.msgs[i].EditedAt = body, &now
	added, removed = diff(mentioned, f.mentions[id]), diff(f.mentions[id], mentioned)
	f.mention(id, mentioned)
	return added, removed, f.err
}

func (f *fakeMessages) DeleteMessage(_ context.Context, channel, id, by string) ([]string, error) {
	i := f.find(channel, id)
	if i < 0 || f.msgs[i].DeletedAt != nil || f.msgs[i].AuthorID != by && !f.mayDelete(by) {
		return nil, domain.ErrNotFound
	}
	now := time.Now()
	f.msgs[i].Body, f.msgs[i].DeletedAt = "", &now
	removed := f.mentions[id]
	delete(f.mentions, id)
	return removed, f.err
}

func (f *fakeMessages) SavePreview(_ context.Context, m domain.Message, p domain.Preview, _ time.Time) error {
	i := f.find(m.ChannelID, m.ID)
	if i < 0 || f.msgs[i].Body != m.Body {
		return domain.ErrNotFound
	}
	f.msgs[i].Preview = &p
	return f.err
}

func (f *fakeMessages) RemovePreview(_ context.Context, channel, id, _ string) error {
	i := f.find(channel, id)
	if i < 0 || f.msgs[i].Preview == nil {
		return domain.ErrNotFound
	}
	f.msgs[i].Preview = nil
	return f.err
}

func (f *fakeMessages) DropPreviews(context.Context) error { return f.err }

func (f *fakeMessages) reaction(channel, id, by, emoji string) (i, at int) {
	if i = f.find(channel, id); i < 0 {
		return i, -1
	}
	return i, slices.IndexFunc(f.msgs[i].Reactions, func(r domain.Reaction) bool { return r.UserID == by && r.Emoji == emoji })
}

func (f *fakeMessages) AddReaction(_ context.Context, channel, id, by, emoji string, limit int) (bool, error) {
	i, at := f.reaction(channel, id, by, emoji)
	switch {
	case i < 0:
		return false, domain.ErrNotFound
	case at >= 0:
		return false, f.err
	case len(f.msgs[i].Reactions) >= limit:
		return false, domain.ErrConflict
	}
	f.msgs[i].Reactions = append(f.msgs[i].Reactions, domain.Reaction{Emoji: emoji, UserID: by})
	return true, f.err
}

func (f *fakeMessages) RemoveReaction(_ context.Context, channel, id, by, emoji string) (bool, error) {
	i, at := f.reaction(channel, id, by, emoji)
	if at < 0 {
		return false, f.err
	}
	f.msgs[i].Reactions = slices.Delete(f.msgs[i].Reactions, at, at+1)
	return true, f.err
}

// fakeReads keeps the last message each "user channel" read.
type fakeReads struct{ last map[string]string }

func (f *fakeReads) Unreads(_ context.Context, user string) ([]domain.Unread, error) {
	return []domain.Unread{{ChannelID: "gen", LastReadID: f.last[user+" gen"]}}, nil
}

func (f *fakeReads) Unread(_ context.Context, user, channel string) (domain.Unread, error) {
	return domain.Unread{ChannelID: channel, LastReadID: f.last[user+" "+channel]}, nil
}

func (f *fakeReads) MarkRead(_ context.Context, user, channel, id string) error {
	if id == "missing" {
		return domain.ErrNotFound
	}
	if f.last == nil {
		f.last = map[string]string{}
	}
	f.last[user+" "+channel] = max(f.last[user+" "+channel], id)
	return nil
}

func (f *fakeReads) SetChannelNotify(_ context.Context, user, channel string, level domain.NotifyLevel) error {
	if f.last == nil {
		f.last = map[string]string{}
	}
	f.last["notify "+user+" "+channel] = string(level)
	return nil
}

// fakeGIFs is a GIF provider with one GIF, "cat-dance".
type fakeGIFs struct{}

var catGIF = domain.GIF{Slug: "cat-dance", Width: 498, Height: 280, Title: "Cat"}

func (fakeGIFs) Search(context.Context, string, int) ([]domain.GIF, error) {
	return []domain.GIF{catGIF}, nil
}

func (fakeGIFs) GIF(_ context.Context, slug string) (domain.GIF, error) {
	if slug == catGIF.Slug {
		return catGIF, nil
	}
	return domain.GIF{}, domain.ErrNotFound
}

func (fakeGIFs) Media(context.Context, string, string) (domain.GIFMedia, error) {
	return domain.GIFMedia{}, domain.ErrNotFound
}
