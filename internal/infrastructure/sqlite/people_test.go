package sqlite

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"
	"github.com/pressly/goose/v3"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// linked makes an account linked to subject at idp, with no password.
func linked(t *testing.T, s *Store, email, name, subject string) domain.User {
	t.Helper()
	ctx := context.Background()
	u, err := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: email, Name: name}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.LinkIdentity(ctx, accounts.ExternalIdentity{UserID: u.ID, Issuer: idp, Subject: subject}); err != nil {
		t.Fatal(err)
	}
	return u
}

// session starts a session of userID with token hash, kipitid's session sid, made at created.
func session(t *testing.T, s *Store, hash, userID, sid string, created time.Time) {
	t.Helper()
	err := s.CreateSession(context.Background(), accounts.Session{ID: hash, TokenHash: hash, UserID: userID, SID: sid,
		CreatedAt: created, LastUsedAt: created, ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
}

func bySubject(s *Store, subject string) (domain.User, error) {
	id, err := s.People(idp).UserID(context.Background(), subject)
	if err != nil {
		return domain.User{}, err
	}
	return s.GetUser(context.Background(), id)
}

// kipitid's people land as users with no email until they sign in here, keyed by issuer and subject; kipitid's
// fields of a user who signed in follow kipitid's. A language kipitchat doesn't know follows the browser.
func TestPeopleUpsert(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	ana := linked(t, s, "ana@example.com", "Ana", "sub-ana")
	for _, u := range []client.User{
		{Subject: "sub-ana", Name: "Ana B", Language: "fr"},
		{Subject: "sub-bo", Name: "Bo", Language: "de"},
		{Subject: "sub-bo", Name: "Bo B", Banned: true},
	} {
		if err := p.UpsertUser(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := s.GetUser(ctx, ana.ID); got.Name != "Ana B" || got.Language != "fr" || got.Email != "ana@example.com" || got.AvatarID != "sub-ana" {
		t.Errorf("ana = %+v", got)
	}
	bo, err := bySubject(s, "sub-bo")
	if err != nil || bo.Name != "Bo B" || bo.Email != "" || bo.Language != "" || !bo.KipitidBanned || bo.AvatarID != "sub-bo" {
		t.Errorf("bo = %+v, %v", bo, err)
	}
	if n, _ := s.CountUsers(ctx); n != 1 {
		t.Errorf("CountUsers = %d: only those on kipitchat count", n)
	}
	if us, _ := s.ListUsers(ctx); len(us) != 1 {
		t.Errorf("ListUsers = %+v", us)
	}
	if sub, err := p.Subject(ctx, bo.ID); err != nil || sub != "sub-bo" {
		t.Errorf("Subject = %q, %v", sub, err)
	}
	other := linked(t, s, "o@example.com", "O", "sub-o")
	if _, err := s.People("https://other.example").Subject(ctx, other.ID); !errors.Is(err, social.ErrNotFound) {
		t.Errorf("another issuer's: %v", err)
	}
	if _, err := s.People("https://other.example").UserID(ctx, "sub-o"); !errors.Is(err, social.ErrNotFound) {
		t.Errorf("another issuer's subject: %v", err)
	}
	if subs, err := p.Subjects(ctx); err != nil || !slices.Equal(subs, []string{"sub-ana", "sub-bo", "sub-o"}) {
		t.Errorf("Subjects = %v, %v", subs, err)
	}
}

// People synced before avatar ids get theirs at the start, by the issuer known to be kipitid: another provider's subject,
// maybe an email, never shows.
func TestFillAvatarIDs(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "kipitchat.db")
	s, err := Open(ctx, path)
	isKind(t, "open", err, nil)
	ana := linked(t, s, "ana@example.com", "Ana", "sub-ana")
	isKind(t, "sync", s.People(idp).UpsertUser(ctx, client.User{Subject: "sub-bo", Name: "Bo"}), nil)
	bo, _ := bySubject(s, "sub-bo")
	cy, di := newUser(t, s, "Cy"), newUser(t, s, "Di")
	for _, i := range []accounts.ExternalIdentity{
		{UserID: ana.ID, Issuer: "https://other.example", Subject: "ana@example.com"},
		{UserID: cy, Issuer: "https://other.example", Subject: "cy@example.com"},
	} {
		_, err := s.LinkIdentity(ctx, i)
		isKind(t, "link", err, nil)
	}
	sub, _ := fs.Sub(migrations, "migrations")
	g, err := goose.NewProvider(goose.DialectSQLite3, s.db.DB, sub)
	isKind(t, "goose", err, nil)
	_, err = g.DownTo(ctx, 16)
	isKind(t, "down", err, nil)
	_ = s.Close()

	s, err = Open(ctx, path)
	isKind(t, "migrate", err, nil)
	defer s.Close()
	if n := count(t, s, "users", "avatar_id != ''"); n != 0 {
		t.Errorf("the migration alone filled %d", n)
	}
	for range 2 { // each start
		isKind(t, "fill", s.People(idp).FillAvatarIDs(ctx), nil)
		for id, want := range map[string]string{ana.ID: "sub-ana", bo.ID: "sub-bo", cy: "", di: ""} {
			if u, err := s.GetUser(ctx, id); err != nil || u.AvatarID != want {
				t.Errorf("%s = %q, %v; want %q", u.Name, u.AvatarID, err, want)
			}
		}
	}
}

// A deleted person goes with everything of theirs; a revoke ends only their sessions made before it, of that kipitid
// session or none when it names one.
func TestPeopleDeleteAndRevoke(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	ana := linked(t, s, "ana@example.com", "Ana", "sub-ana")
	bo := linked(t, s, "bo@example.com", "Bo", "sub-bo")
	old := time.Now().Add(-time.Hour)
	session(t, s, "ana-1", ana.ID, "sid-1", old)
	session(t, s, "ana-2", ana.ID, "sid-2", old)
	session(t, s, "ana-3", ana.ID, "", old)
	session(t, s, "ana-4", ana.ID, "", time.Now())
	session(t, s, "bo-1", bo.ID, "", old)
	gone := func(hashes ...string) {
		t.Helper()
		for _, h := range hashes {
			if _, err := s.GetSession(ctx, h); !domain.IsKind(err, domain.ErrNotFound) {
				t.Errorf("%s: %v", h, err)
			}
		}
	}
	if err := p.RevokeSessions(ctx, "sub-ana", "sid-1", old.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	gone("ana-1", "ana-3")
	if got, _ := s.GetUser(ctx, ana.ID); got.SessionsRevokedAt != nil {
		t.Errorf("one kipitid session's sign-out is no sign-out everywhere: %+v", got.SessionsRevokedAt)
	}
	at := old.Add(time.Minute).UTC().Truncate(time.Millisecond)
	if err := p.RevokeSessions(ctx, "sub-ana", "", at); err != nil {
		t.Fatal(err)
	}
	gone("ana-2")
	for _, h := range []string{"ana-4", "bo-1"} {
		if _, err := s.GetSession(ctx, h); err != nil {
			t.Errorf("%s: %v", h, err)
		}
	}
	if got, _ := s.GetUser(ctx, ana.ID); got.SessionsRevokedAt == nil || !got.SessionsRevokedAt.Equal(at) {
		t.Errorf("sessions revoked at %v, want %v", got.SessionsRevokedAt, at)
	}
	// An older sign-out everywhere arriving late doesn't move it back.
	if err := p.RevokeSessions(ctx, "sub-ana", "", old); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetUser(ctx, ana.ID); !got.SessionsRevokedAt.Equal(at) {
		t.Errorf("moved back to %v", got.SessionsRevokedAt)
	}
	if err := p.RevokeSessions(ctx, "sub-nobody", "", time.Now()); err != nil {
		t.Errorf("revoking no one: %v", err)
	}

	if err := p.DeleteUser(ctx, "sub-bo"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetUser(ctx, bo.ID); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("bo: %v", err)
	}
	gone("bo-1")
	if err := p.DeleteUser(ctx, "sub-bo"); err != nil {
		t.Errorf("deleting no one: %v", err)
	}
}

// The cursor starts at zero, and keeps what was set.
func TestPeopleCursor(t *testing.T) {
	ctx := context.Background()
	p := newStore(t).People(idp)
	if c, err := p.Cursor(ctx); err != nil || c != (client.Cursor{}) {
		t.Fatalf("first cursor = %+v, %v", c, err)
	}
	want := client.Cursor{Epoch: "e1", Seq: 1764417600000000}
	if err := p.SetCursor(ctx, want); err != nil {
		t.Fatal(err)
	}
	if c, err := p.Cursor(ctx); err != nil || c != want {
		t.Errorf("cursor = %+v, %v", c, err)
	}
}

// A link takes kipitid's profile and ban, the person's the sync made, and owes kipitid the link until it's settled.
func TestHandOver(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	if err := p.UpsertUser(ctx, client.User{Subject: "sub-ana", Name: "Ana K", Language: "en", Banned: true}); err != nil {
		t.Fatal(err)
	}
	ana, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "ana@example.com", Name: "Ana", Language: "fr", PasswordHash: "h"}})
	bo, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "bo@example.com", Name: "Bo", PasswordHash: "h"}})
	for id, subject := range map[string]string{ana.ID: "sub-ana", bo.ID: "sub-bo"} {
		if err := s.HandOver(ctx, accounts.ExternalIdentity{UserID: id, Issuer: idp, Subject: subject}); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := s.GetUser(ctx, ana.ID)
	if !got.LinkOwed || got.Name != "Ana K" || got.Language != "en" || !got.KipitidBanned || got.PasswordHash != "h" {
		t.Errorf("ana linked = %+v", got)
	}
	if id, _ := p.UserID(ctx, "sub-ana"); id != ana.ID {
		t.Errorf("sub-ana is %q's", id)
	}
	if got, _ := s.GetUser(ctx, bo.ID); !got.LinkOwed || got.Name != "Bo" {
		t.Errorf("bo, no person yet = %+v", got)
	}
	if owed, err := s.OwedLinks(ctx); err != nil || len(owed) != 2 {
		t.Errorf("owed = %+v, %v", owed, err)
	}
	if err := s.SettleLink(ctx, bo.ID); err != nil {
		t.Fatal(err)
	}
	if owed, _ := s.OwedLinks(ctx); !slices.Equal(owed, []string{ana.ID}) {
		t.Errorf("owed = %+v", owed)
	}
	if err := s.HandOver(ctx, accounts.ExternalIdentity{UserID: "nobody", Issuer: idp, Subject: "sub-x"}); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("no account: %v", err)
	}
}

// Leaving kipitchat takes everything of the user's but what kipitid owns: their row, back to not on kipitchat yet,
// with their identity. An account not linked is deleted.
func TestLeaveUser(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "ana@example.com", Name: "Ana", Language: "fr",
		Groups: []string{accounts.GroupAdmin}}})
	if _, err := s.LinkIdentity(ctx, accounts.ExternalIdentity{UserID: ana.ID, Issuer: idp, Subject: "sub-ana"}); err != nil {
		t.Fatal(err)
	}
	session(t, s, "ana", ana.ID, "", time.Now())
	if err := s.LeaveUser(ctx, ana.ID); !domain.IsKind(err, domain.ErrConflict) {
		t.Errorf("the last admin: %v", err)
	}
	al, err := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "al@example.com", Name: "Al", Groups: []string{accounts.GroupAdmin}}})
	if err != nil {
		t.Fatal(err)
	}
	club, banned := newCommunity(t, s, al.ID), newCommunity(t, s, al.ID)
	for _, c := range []string{club, banned} {
		if _, err := s.JoinCommunity(ctx, invite(t, s, c, al.ID, domain.CommunityInvite{}), ana.ID); err != nil {
			t.Fatal(err)
		}
	}
	isKind(t, "ban", s.BanUser(ctx, domain.Ban{CommunityID: banned, UserID: ana.ID, By: al.ID, Reason: "spam"}), nil)
	if err := s.LeaveUser(ctx, ana.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetUser(ctx, ana.ID)
	if err != nil || got.Email != "" || got.IsAdmin() || got.Name != "Ana" || got.Language != "fr" {
		t.Errorf("ana = %+v, %v", got, err)
	}
	if _, err := s.GetSession(ctx, "ana"); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("her session: %v", err)
	}
	if i, err := s.GetIdentity(ctx, idp, "sub-ana"); err != nil || i.UserID != ana.ID {
		t.Errorf("her identity = %+v, %v", i, err)
	}
	if _, err := s.Member(ctx, club, ana.ID); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("her membership: %v", err)
	}
	if bans, err := s.Bans(ctx, banned); err != nil || len(bans) != 1 || bans[0].UserID != ana.ID || bans[0].Reason != "spam" {
		t.Errorf("her ban = %+v, %v", bans, err)
	}
	bo, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "bo@example.com", Name: "Bo", PasswordHash: "h"}})
	if err := s.LeaveUser(ctx, bo.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetUser(ctx, bo.ID); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("bo, not linked: %v", err)
	}
	if err := s.LeaveUser(ctx, "nobody"); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("no one: %v", err)
	}
}
