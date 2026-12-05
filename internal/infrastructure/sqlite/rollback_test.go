package sqlite

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// failOn makes the statement a trigger fires on fail, until the test ends.
func failOn(t *testing.T, s *Store, when string) {
	t.Helper()
	ctx := context.Background()
	if _, err := s.db.ExecContext(ctx, "CREATE TRIGGER fail "+when+" BEGIN SELECT RAISE(ABORT, 'no'); END"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = s.db.ExecContext(ctx, "DROP TRIGGER fail") })
}

// A deletion whose unreads can't go fails whole: the account, its messages and its unreads stay; so does leaving a
// community, a kick or a ban whose unreads there can't go.
func TestUnreadsRollBack(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
	_, err := s.LinkIdentity(ctx, accounts.ExternalIdentity{UserID: ana, Issuer: idp, Subject: "sub-ana"})
	isKind(t, "link", err, nil)
	club := newCommunity(t, s, bo)
	gen := general(t, s, club)
	member(t, s, club, bo, ana)
	hers := post(t, s, gen, ana, "mine", "")
	seedUnreads(t, s, ana, gen, post(t, s, gen, bo, "@Ana", ""))
	seedUnreads(t, s, bo, gen, hers)

	paths := map[string]func() error{
		"own deletion":        func() error { return s.DeleteUser(ctx, ana) },
		"at kipitid":          func() error { return s.People(idp).DeleteUser(ctx, "sub-ana") },
		"leave":               func() error { return s.LeaveUser(ctx, ana) },
		"leave the community": func() error { return s.RemoveMember(ctx, club, ana, ana) },
		"kick":                func() error { return s.RemoveMember(ctx, club, ana, bo) },
		"ban":                 func() error { return s.BanUser(ctx, domain.Ban{CommunityID: club, UserID: ana, By: bo}) },
	}
	for _, when := range []string{
		"BEFORE DELETE ON read_states",
		"BEFORE DELETE ON mentions WHEN OLD.user_id = '" + bo + "'", // her message's mention of Bo
	} {
		failOn(t, s, when)
		for name, del := range paths {
			if strings.Contains(when, "OLD.user_id") && !slices.Contains([]string{"own deletion", "at kipitid", "leave"}, name) {
				continue // leaving a community keeps one's messages, and their mentions
			}
			if err := del(); err == nil {
				t.Errorf("%s with %s: no error", name, when)
			}
			if _, err := s.Member(ctx, club, ana); err != nil || count(t, s, "read_states", "user_id = ?", ana) != 1 {
				t.Fatalf("%s with %s: rolled forward: %v", name, when, err)
			}
		}
		_, _ = s.db.ExecContext(ctx, "DROP TRIGGER fail")
	}
}
