package sqlite

import (
	"context"
	"io/fs"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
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

// Two conversations become one though a friend used the same nonce in both: neither a link nor leaving kipitid is stuck on it.
func TestMergeDirectSameNonce(t *testing.T) {
	ctx := context.Background()
	send := func(t *testing.T, s *Store, ch, by string) {
		t.Helper()
		isKind(t, "send", create(s, domain.Message{ID: ids.New(), ChannelID: ch, AuthorID: by, Nonce: "same", Body: "x"}), nil)
	}
	t.Run("a link", func(t *testing.T) {
		s := newStore(t)
		bo, own := newUser(t, s, "bo"), newUser(t, s, "own")
		ana := linked(t, s, "ana@b.c", "ana", "sub-ana").ID
		isKind(t, "leaves", s.LeaveUser(ctx, ana), nil)
		befriend(t, s, bo, ana, true)
		befriend(t, s, bo, own, true)
		send(t, s, open(t, s, bo, ana), bo)
		send(t, s, open(t, s, bo, own), bo)
		if err := s.HandOver(ctx, accounts.ExternalIdentity{UserID: own, Issuer: idp, Subject: "sub-ana"}); err != nil {
			t.Fatalf("ana can't link her account: %v", err)
		}
		ch := open(t, s, bo, own)
		if ms, err := s.Messages(ctx, bo, ch, "", "", 50); err != nil || len(ms) != 2 {
			t.Errorf("%d messages, %v", len(ms), err)
		}
	})
	t.Run("leaving kipitid", func(t *testing.T) {
		s := newStore(t)
		boss, bo, ana := linked(t, s, "boss@b.c", "boss", "sub-boss").ID, linked(t, s, "bo@b.c", "bo", "sub-bo").ID, linked(t, s, "ana@b.c", "ana", "sub-ana").ID
		befriend(t, s, bo, ana, true)
		send(t, s, open(t, s, bo, ana), bo)
		isKind(t, "leave", s.Leave(ctx, idp, boss), nil)
		isKind(t, "ana's own way in", s.UpdatePassword(ctx, ana, "h"), nil)
		isKind(t, "rejoin", s.Rejoin(ctx, idp), nil)
		isKind(t, "sync", s.People(idp).UpsertUser(ctx, client.User{Subject: "sub-ana", Name: "ana"}), nil)
		beside, err := bySubject(s, "sub-ana")
		isKind(t, "beside", err, nil)
		befriend(t, s, bo, beside.ID, true)
		send(t, s, open(t, s, bo, beside.ID), bo)
		if err := s.Leave(ctx, idp, boss); err != nil {
			t.Errorf("one friend's nonce keeps the whole server from leaving: %v", err)
		}
	})
}

// Back down, a nonce taken from a message doesn't clash with another that is a message's id.
func TestNonceMigrationDownID(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana := newUser(t, s, "Ana")
	var chs []string
	for range 3 {
		chs = append(chs, general(t, s, newCommunity(t, s, ana)))
	}
	second := ids.New()
	sub, _ := fs.Sub(migrations, "migrations")
	g, err := goose.NewProvider(goose.DialectSQLite3, s.db.DB, sub)
	isKind(t, "goose", err, nil)
	for i, m := range []struct{ id, nonce string }{{ids.New(), "n"}, {second, "n"}, {ids.New(), second}} {
		isKind(t, "send", create(s, domain.Message{ID: m.id, ChannelID: chs[i], AuthorID: ana, Nonce: m.nonce, Body: "x"}), nil)
	}
	if _, err := g.DownTo(ctx, 14); err != nil {
		t.Errorf("down: %v", err)
	}
}
