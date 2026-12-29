package sqlite

import (
	"context"
	"io/fs"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

// Taking a reaction back checks, as it is made, that its maker is in the channel still.
func TestUnreactTakenOut(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
	club := newCommunity(t, s, ana)
	member(t, s, club, ana, bo)
	den, err := s.CreateChannel(ctx, domain.Channel{ID: ids.New(), CommunityID: club, Kind: domain.ChannelText, Name: "den", Private: true}, ana)
	isKind(t, "create", err, nil)
	isKind(t, "add", s.AddToChannel(ctx, den.ID, bo, ana), nil)
	m := post(t, s, den.ID, ana, "x", "")
	react(t, s, den.ID, m, bo)
	var emoji string
	isKind(t, "emoji", s.db.NewRaw("SELECT emoji FROM reactions").Scan(ctx, &emoji), nil)
	isKind(t, "remove", s.RemoveFromChannel(ctx, den.ID, bo, ana), nil)
	if removed, err := s.RemoveReaction(ctx, den.ID, m, bo, emoji); removed {
		t.Errorf("out of the channel, a write there landed: %v", err)
	}
}

// Channels from before the migration stay everyone's, with their messages; back down, a private one goes whole.
func TestPrivateChannelsMigration(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	sub, _ := fs.Sub(migrations, "migrations")
	g, err := goose.NewProvider(goose.DialectSQLite3, s.db.DB, sub)
	isKind(t, "goose", err, nil)
	ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
	club := newCommunity(t, s, ana)
	member(t, s, club, ana, bo)
	gen := general(t, s, club)
	post(t, s, gen, ana, "old words", "")
	den, err := s.CreateChannel(ctx, domain.Channel{ID: ids.New(), CommunityID: club, Kind: domain.ChannelText, Name: "den", Private: true}, ana)
	isKind(t, "create", err, nil)
	post(t, s, den.ID, ana, "secret", post(t, s, den.ID, ana, "secret", ""))
	_, err = g.DownTo(ctx, 11)
	isKind(t, "down", err, nil)
	if n := indexed(t, s, "secret"); n != 0 {
		t.Errorf("%d private words left", n)
	}
	_, err = g.Up(ctx)
	isKind(t, "up", err, nil)
	chs, err := s.Channels(ctx, bo, club)
	if err != nil || len(chs) != 1 || chs[0].ID != gen || chs[0].Private {
		t.Errorf("channels %+v, %v", chs, err)
	}
	if ms, err := s.Messages(ctx, bo, gen, "", "", 50); err != nil || len(ms) != 1 {
		t.Errorf("messages %+v, %v", ms, err)
	}
}

// Gone from kipitchat but kept as kipitid's person, under the same id, someone back in the community isn't back in the channel.
func TestPrivateChannelLeftAndBack(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newUser(t, s, "Ana"), linked(t, s, "bo@kipitchat.test", "Bo", "bo-subject").ID
	club := newCommunity(t, s, ana)
	member(t, s, club, ana, bo)
	den, err := s.CreateChannel(ctx, domain.Channel{ID: ids.New(), CommunityID: club, Kind: domain.ChannelText, Name: "den", Private: true}, ana)
	isKind(t, "create", err, nil)
	isKind(t, "add", s.AddToChannel(ctx, den.ID, bo, ana), nil)
	isKind(t, "leave kipitchat", s.LeaveUser(ctx, bo), nil)
	if n := count(t, s, "users", "id = ?", bo); n != 1 {
		t.Fatalf("%d people of that id", n)
	}
	member(t, s, club, ana, bo)
	_, err = s.Channel(ctx, bo, den.ID)
	isKind(t, "back", err, domain.ErrNotFound)
}

// A nonce is its author's key in one channel. Back down, one used in two is the older message's alone.
func TestNonceMigration(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	sub, _ := fs.Sub(migrations, "migrations")
	g, err := goose.NewProvider(goose.DialectSQLite3, s.db.DB, sub)
	isKind(t, "goose", err, nil)
	ana := newUser(t, s, "Ana")
	club, other := newCommunity(t, s, ana), newCommunity(t, s, ana)
	gen, away := general(t, s, club), general(t, s, other)
	send := func(channel string) error {
		return create(s, domain.Message{ID: ids.New(), ChannelID: channel, AuthorID: ana, Nonce: "n", Body: "x"})
	}
	isKind(t, "send", send(gen), nil)
	isKind(t, "again", send(gen), domain.ErrConflict)
	isKind(t, "elsewhere", send(away), nil)
	_, err = g.DownTo(ctx, 14)
	isKind(t, "down", err, nil)
	if n := count(t, s, "messages", "channel_id = ? AND nonce = 'n'", gen); n != 1 {
		t.Error("the older message lost its nonce")
	}
	if n := count(t, s, "messages", "nonce = ?", "n"); n != 1 {
		t.Errorf("%d messages of that nonce", n)
	}
	_, err = g.Up(ctx)
	isKind(t, "up", err, nil)
	isKind(t, "again, back up", send(gen), domain.ErrConflict)
}

// Every change to a community's channels checks, as it is made, that its maker manages them still.
func TestChannelsManaged(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
	club := newCommunity(t, s, ana)
	member(t, s, club, ana, bo)
	gen := general(t, s, club)
	den, err := s.CreateChannel(ctx, domain.Channel{ID: ids.New(), CommunityID: club, Kind: domain.ChannelText, Name: "den", Private: true}, ana)
	isKind(t, "create", err, nil)
	for _, who := range []struct {
		id   string
		want error
	}{{bo, domain.ErrNotFound}, {newUser(t, s, "Out"), domain.ErrNotFound}, {ana, nil}} {
		_, err := s.CreateChannel(ctx, domain.Channel{ID: ids.New(), CommunityID: club, Kind: domain.ChannelText, Name: "new"}, who.id)
		isKind(t, "create", err, who.want)
		isKind(t, "rename", s.RenameChannel(ctx, gen, "lobby", who.id), who.want)
		isKind(t, "add", s.AddToChannel(ctx, den.ID, bo, who.id), who.want)
		chs, _ := s.Channels(ctx, ana, club)
		var order []string
		for _, c := range chs {
			order = append(order, c.ID)
		}
		isKind(t, "order", s.OrderChannels(ctx, club, order, who.id), who.want)
	}
	// In the channel, a member still doesn't manage it.
	isKind(t, "bo takes themself out", s.RemoveFromChannel(ctx, den.ID, bo, bo), domain.ErrNotFound)
	isKind(t, "bo deletes it", s.DeleteChannel(ctx, den.ID, bo), domain.ErrNotFound)
}
