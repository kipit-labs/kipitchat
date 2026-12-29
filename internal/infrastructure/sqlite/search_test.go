package sqlite

import (
	"context"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/pressly/goose/v3"
)

// finds are the bodies me finds for q in room, newest first.
func finds(t *testing.T, s *Store, me, room, q string) (out []string) {
	t.Helper()
	ms, err := s.SearchMessages(context.Background(), me, room, q, "", 50)
	isKind(t, "search "+q, err, nil)
	for _, m := range ms {
		out = append(out, m.Body)
	}
	return out
}

// indexed is how many messages of the whole index have word, whoever may read them.
func indexed(t *testing.T, s *Store, word string) int {
	t.Helper()
	return count(t, s, "messages_fts", "messages_fts MATCH ?", word)
}

func TestSearch(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo, cy := newUser(t, s, "Ana"), newUser(t, s, "Bo"), newUser(t, s, "Cy")
	club, other := newCommunity(t, s, ana), newCommunity(t, s, cy)
	gen := general(t, s, club)
	post(t, s, gen, ana, "Les tomates sont mûres", "")
	post(t, s, gen, ana, `say "hi" to foo-bar AND baz*`, "")
	last := post(t, s, gen, ana, "Tomate !", "")
	post(t, s, general(t, s, other), cy, "tomates elsewhere", "")

	for q, want := range map[string][]string{
		"tomate":                 {"Tomate !", "Les tomates sont mûres"}, // begun
		"TOMATES":                {"Les tomates sont mûres"},
		"mures les":              {"Les tomates sont mûres"},
		"mur tomates":            nil, // only the last word may be begun
		"t":                      nil,
		"foo-bar":                {`say "hi" to foo-bar AND baz*`},
		`"hi"`:                   {`say "hi" to foo-bar AND baz*`},
		"foo bar":                {`say "hi" to foo-bar AND baz*`},
		"foo AND baz":            {`say "hi" to foo-bar AND baz*`},
		`body:tomate`:            nil,
		`tomate" OR "foo`:        nil,
		"tomate OR foo":          nil,
		"NEAR(tomate, sont)":     nil,
		"tomates\x00sont":        {"Les tomates sont mûres"},
		"* ^ ( ) - : \" tomates": {"Les tomates sont mûres"},
		"🎉 !":                    nil,
		"":                       nil,
	} {
		if got := finds(t, s, ana, club, q); !slices.Equal(got, want) {
			t.Errorf("%q finds %q, want %q", q, got, want)
		}
	}
	// Who isn't in it finds nothing, and neither does who left.
	if got := finds(t, s, bo, club, "tomates"); got != nil {
		t.Errorf("a stranger finds %q", got)
	}
	member(t, s, club, ana, bo)
	if got := finds(t, s, bo, club, "tomates"); len(got) != 1 {
		t.Errorf("a member finds %q", got)
	}
	isKind(t, "leave", s.RemoveMember(ctx, club, bo, bo), nil)
	if got := finds(t, s, bo, club, "tomates"); got != nil {
		t.Errorf("a past member finds %q", got)
	}

	ms, err := s.SearchMessages(ctx, ana, club, "tomat", "", 1)
	if err != nil || len(ms) != 1 || ms[0].ID != last || ms[0].AuthorName != "Ana" || ms[0].ChannelID != gen {
		t.Fatalf("first page %+v, %v", ms, err)
	}
	if ms, err = s.SearchMessages(ctx, ana, club, "tomat", last, 1); err != nil || len(ms) != 1 || ms[0].Body != "Les tomates sont mûres" {
		t.Errorf("second page %+v, %v", ms, err)
	}
	isKind(t, "edit", edit(s, gen, last, ana, "Courgette"), nil)
	if got := finds(t, s, ana, club, "tomate"); len(got) != 1 || indexed(t, s, "tomate") != 0 || len(finds(t, s, ana, club, "courgette")) != 1 {
		t.Errorf("edited, finds %q", got)
	}
}

// A conversation is searched by its two people alone, friends still or not.
func TestSearchDirect(t *testing.T) {
	s := newStore(t)
	ana, bo, cy := newUser(t, s, "Ana"), newUser(t, s, "Bo"), newUser(t, s, "Cy")
	befriend(t, s, ana, bo, true)
	d := open(t, s, ana, bo)
	write(t, s, d, ana, "the secret plum")
	for who, want := range map[string]int{ana: 1, bo: 1, cy: 0} {
		if got := finds(t, s, who, d, "plum"); len(got) != want {
			t.Errorf("%s finds %q", who, got)
		}
	}
}

// Whatever takes a message away takes its words out of the index: deleting it, its channel, its community, its author's
// account by any way.
func TestSearchForgets(t *testing.T) {
	ctx := context.Background()
	for name, del := range map[string]func(s *Store, club, gen, ana, id string) error{
		"message":    func(s *Store, _, gen, ana, id string) error { return del(s, gen, id, ana) },
		"channel":    func(s *Store, _, gen, _, _ string) error { return s.DeleteChannel(ctx, gen) },
		"community":  func(s *Store, club, _, _, _ string) error { return s.DeleteCommunity(ctx, club) },
		"account":    func(s *Store, _, _, ana, _ string) error { return s.DeleteUser(ctx, ana) },
		"at kipitid": func(s *Store, _, _, _, _ string) error { return s.People(idp).DeleteUser(ctx, "sub-ana") },
		"leaving":    func(s *Store, _, _, ana, _ string) error { return s.LeaveUser(ctx, ana) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
			_, err := s.LinkIdentity(ctx, accounts.ExternalIdentity{UserID: ana, Issuer: idp, Subject: "sub-ana"})
			isKind(t, "link", err, nil)
			club := newCommunity(t, s, bo)
			gen := general(t, s, club)
			member(t, s, club, bo, ana)
			id := post(t, s, gen, ana, "plum", "")
			if indexed(t, s, "plum") != 1 {
				t.Fatal("not indexed")
			}
			isKind(t, name, del(s, club, gen, ana, id), nil)
			if n := indexed(t, s, "plum"); n != 0 {
				t.Errorf("%d left in the index", n)
			}
			if _, err := s.db.ExecContext(ctx, "INSERT INTO messages_fts (messages_fts) VALUES ('integrity-check')"); err != nil {
				t.Error(err)
			}
		})
	}
}

// The messages of before the index are found once migrated, and still after a VACUUM, the backup's, which renumbers
// SQLite's own rowids.
func TestSearchMigration(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "kipitchat.db")
	s, err := Open(ctx, path)
	isKind(t, "open", err, nil)
	ana := newUser(t, s, "Ana")
	club := newCommunity(t, s, ana)
	gen := general(t, s, club)
	gone := post(t, s, gen, ana, "first plum", "")
	post(t, s, gen, ana, "second plum", "")
	post(t, s, gen, ana, "third plum", "")
	isKind(t, "delete", del(s, gen, gone, ana), nil)
	sub, _ := fs.Sub(migrations, "migrations")
	g, err := goose.NewProvider(goose.DialectSQLite3, s.db.DB, sub)
	isKind(t, "goose", err, nil)
	_, err = g.DownTo(ctx, 9)
	isKind(t, "down", err, nil)
	_ = s.Close()

	s, err = Open(ctx, path)
	isKind(t, "migrate", err, nil)
	want := []string{"third plum", "second plum"}
	if got := finds(t, s, ana, club, "plum"); !slices.Equal(got, want) {
		t.Errorf("migrated, finds %q", got)
	}
	copied := filepath.Join(t.TempDir(), "copy.db")
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", copied); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	s, err = Open(ctx, copied)
	isKind(t, "open the copy", err, nil)
	defer s.Close()
	post(t, s, gen, ana, "fourth plum", "")
	if got := finds(t, s, ana, club, "plum"); !slices.Equal(got, append([]string{"fourth plum"}, want...)) {
		t.Errorf("from the copy, finds %q", got)
	}
}
