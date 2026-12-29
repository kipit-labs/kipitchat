package sqlite

import (
	"context"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

// seedUnreads gives user a mention, a read state and a notify level in channel, a push subscription and a reaction.
func seedUnreads(t *testing.T, s *Store, user, channel, message string) {
	t.Helper()
	ctx := context.Background()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO mentions (user_id, channel_id, message_id) VALUES (?, ?, ?)", []any{user, channel, message}},
		{"INSERT INTO read_states (user_id, channel_id, last_read_id) VALUES (?, ?, ?) ON CONFLICT DO NOTHING", []any{user, channel, message}},
		{"INSERT INTO notify_prefs (user_id, channel_id, level) VALUES (?, ?, 'all')", []any{user, channel}},
		{"INSERT INTO push_subscriptions (id, user_id, session_id, name, endpoint, p256dh, auth, created_at) VALUES (?, ?, 's', 'n', ?, 'k', 'a', ?)",
			[]any{ids.New(), user, "https://fcm.googleapis.com/" + ids.New(), now()}},
		{"INSERT INTO reactions (message_id, user_id, emoji, created_at) VALUES (?, ?, '👍', ?)", []any{message, user, now()}},
	} {
		if _, err := s.db.ExecContext(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
}

// count is how many rows of table hold user_id ? (and the extra condition, with its arguments).
func count(t *testing.T, s *Store, table, where string, args ...any) int {
	t.Helper()
	var n int
	if err := s.db.NewRaw("SELECT count(*) FROM "+table+" WHERE "+where, args...).Scan(context.Background(), &n); err != nil {
		t.Fatal(err)
	}
	return n
}

var unreadTables = []string{"mentions", "read_states", "notify_prefs", "push_subscriptions", "reactions"}

// Every way an account goes erases its mentions, read states, notify levels and push subscriptions, and the mentions
// its messages made, in its transaction; a deletion that forgets them fails.
func TestEraseUnreads(t *testing.T) {
	ctx := context.Background()
	for name, del := range map[string]func(s *Store, ana string) error{
		"own deletion":      func(s *Store, ana string) error { return s.DeleteUser(ctx, ana) },
		"at kipitid":        func(s *Store, _ string) error { return s.People(idp).DeleteUser(ctx, "sub-ana") },
		"leave, not linked": func(s *Store, ana string) error { return s.LeaveUser(ctx, ana) },
		"leave, linked":     func(s *Store, ana string) error { return s.LeaveUser(ctx, ana) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
			if name != "leave, not linked" {
				_, err := s.LinkIdentity(ctx, accounts.ExternalIdentity{UserID: ana, Issuer: idp, Subject: "sub-ana"})
				isKind(t, "link", err, nil)
			}
			club := newCommunity(t, s, bo)
			gen := general(t, s, club)
			member(t, s, club, bo, ana)
			hers := post(t, s, gen, ana, "@Bo", "")
			seedUnreads(t, s, ana, gen, post(t, s, gen, bo, "@Ana", ""))
			seedUnreads(t, s, bo, gen, hers) // a mention her message made

			isKind(t, "gone", del(s, ana), nil)
			for _, table := range unreadTables {
				if n := count(t, s, table, "user_id = ?", ana); n != 0 {
					t.Errorf("%s: %d rows of hers left", table, n)
				}
			}
			if n := count(t, s, "mentions", "message_id = ?", hers); n != 0 {
				t.Errorf("her message's mentions left: %d", n)
			}
			if n := count(t, s, "read_states", "user_id = ?", bo); n != 1 {
				t.Errorf("Bo's read state went: %d", n)
			}
		})
	}

	for _, table := range unreadTables {
		t.Run("raw delete with "+table, func(t *testing.T) {
			s := newStore(t)
			ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
			club := newCommunity(t, s, bo)
			gen := general(t, s, club)
			seedUnreads(t, s, ana, gen, post(t, s, gen, bo, "hi", ""))
			for _, other := range unreadTables {
				if other != table {
					_, _ = s.db.ExecContext(ctx, "DELETE FROM "+other+" WHERE user_id = ?", ana)
				}
			}
			if _, err := s.db.ExecContext(ctx, "DELETE FROM users WHERE id = ?", ana); err == nil {
				t.Errorf("a deletion that forgets %s went through", table)
			}
		})
	}
}

// Leaving a community, a kick or a ban forgets the person's mentions, read states and notify levels there, not in
// their other communities; their push subscriptions stay, and their reactions as their messages.
func TestForgetInCommunity(t *testing.T) {
	ctx := context.Background()
	for name, out := range map[string]func(s *Store, club, owner, ana string) error{
		"leave": func(s *Store, club, _, ana string) error { return s.RemoveMember(ctx, club, ana, ana) },
		"kick":  func(s *Store, club, owner, ana string) error { return s.RemoveMember(ctx, club, ana, owner) },
		"ban": func(s *Store, club, owner, ana string) error {
			return s.BanUser(ctx, domain.Ban{CommunityID: club, UserID: ana, By: owner})
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
			club, other := newCommunity(t, s, bo), newCommunity(t, s, bo)
			gen, away := general(t, s, club), general(t, s, other)
			member(t, s, club, bo, ana)
			member(t, s, other, bo, ana)
			seedUnreads(t, s, ana, gen, post(t, s, gen, bo, "@Ana", ""))
			seedUnreads(t, s, ana, away, post(t, s, away, bo, "@Ana", ""))

			isKind(t, name, out(s, club, bo, ana), nil)
			for _, table := range unreadTables[:3] {
				if n := count(t, s, table, "user_id = ? AND channel_id = ?", ana, gen); n != 0 {
					t.Errorf("%s: %d rows left in the community", table, n)
				}
				if n := count(t, s, table, "user_id = ? AND channel_id = ?", ana, away); n != 1 {
					t.Errorf("%s: %d rows in her other community", table, n)
				}
			}
			if n := count(t, s, "push_subscriptions", "user_id = ?", ana); n != 2 {
				t.Errorf("push subscriptions = %d", n)
			}
			if n := count(t, s, "reactions", "user_id = ?", ana); n != 2 {
				t.Errorf("reactions = %d", n)
			}
		})
	}
}
