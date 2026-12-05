package sqlite

import (
	"context"
	"slices"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

// mentionsOf are who the message mentions, sorted.
func mentionsOf(t *testing.T, s *Store, message string) []string {
	t.Helper()
	var users []string
	if err := s.db.NewRaw("SELECT user_id FROM mentions WHERE message_id = ? ORDER BY user_id", message).Scan(context.Background(), &users); err != nil {
		t.Fatal(err)
	}
	return users
}

func sorted(ss []string) []string { return slices.Sorted(slices.Values(ss)) }

// A message mentions only members, in its transaction; an edit changes who and says what changed, checked as the
// edit is; a delete takes them all.
func TestMentionsStore(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo, cy, out := newUser(t, s, "Ana"), newUser(t, s, "Bo"), newUser(t, s, "Cy"), newUser(t, s, "Out")
	club := newCommunity(t, s, ana)
	gen := general(t, s, club)
	member(t, s, club, ana, bo)
	member(t, s, club, ana, cy)

	m := domain.Message{ID: ids.New(), ChannelID: gen, AuthorID: ana, Nonce: ids.New(), Body: "@Bo @Out"}
	got, err := s.CreateMessage(ctx, m, []string{bo, out, "nobody"})
	if err != nil || !slices.Equal(got, []string{bo}) || !slices.Equal(mentionsOf(t, s, m.ID), []string{bo}) {
		t.Fatalf("created: mentioned %v, %v; stored %v", got, err, mentionsOf(t, s, m.ID))
	}

	added, removed, err := s.EditMessage(ctx, gen, m.ID, ana, "@Cy @Bo", []string{cy, bo})
	if err != nil || !slices.Equal(added, []string{cy}) || len(removed) != 0 {
		t.Fatalf("edit: added %v, removed %v, %v", added, removed, err)
	}
	added, removed, err = s.EditMessage(ctx, gen, m.ID, ana, "nobody", nil)
	if err != nil || len(added) != 0 || !slices.Equal(sorted(removed), sorted([]string{bo, cy})) || len(mentionsOf(t, s, m.ID)) != 0 {
		t.Fatalf("edit to none: added %v, removed %v, %v", added, removed, err)
	}
	_, _, err = s.EditMessage(ctx, gen, m.ID, bo, "@Cy", []string{cy})
	if isKind(t, "edit, not the author", err, domain.ErrNotFound); len(mentionsOf(t, s, m.ID)) != 0 {
		t.Error("a refused edit mentions")
	}

	_, _, err = s.EditMessage(ctx, gen, m.ID, ana, "@Bo", []string{bo})
	isKind(t, "edit", err, nil)
	removed, err = s.DeleteMessage(ctx, gen, m.ID, bo)
	if isKind(t, "delete, not allowed", err, domain.ErrNotFound); len(removed) != 0 {
		t.Errorf("a refused delete unmentions %v", removed)
	}
	removed, err = s.DeleteMessage(ctx, gen, m.ID, ana)
	if err != nil || !slices.Equal(removed, []string{bo}) || len(mentionsOf(t, s, m.ID)) != 0 {
		t.Fatalf("delete: removed %v, %v", removed, err)
	}
}
