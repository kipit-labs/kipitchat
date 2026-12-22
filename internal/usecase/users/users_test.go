package users

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

var ctx = context.Background()

// fakeUsers is the store in memory; the accounts module's methods it doesn't need stay nil.
type fakeUsers struct {
	domain.AccountRepository
	users      map[string]domain.User
	identities map[string]bool
	left       []string
	deleted    []string
	err        error
}

func newFake(us ...domain.User) *fakeUsers {
	f := &fakeUsers{users: map[string]domain.User{}, identities: map[string]bool{}}
	for _, u := range us {
		f.users[u.ID] = u
	}
	return f
}

func (f *fakeUsers) UpdateProfile(_ context.Context, u domain.User) error {
	if f.err != nil {
		return f.err
	}
	f.users[u.ID] = u
	return nil
}

func (f *fakeUsers) ListIdentities(_ context.Context, id string) ([]accounts.ExternalIdentity, error) {
	if f.identities[id] {
		return []accounts.ExternalIdentity{{UserID: id, Subject: "sub-" + id}}, f.err
	}
	// Not linked, but known from before kipitchat left kipitid.
	return []accounts.ExternalIdentity{{UserID: id, Issuer: accounts.LeftIssuer("https://id.example.com"), Subject: "sub-" + id}}, f.err
}

func (f *fakeUsers) LeaveUser(_ context.Context, id string) error {
	f.left = append(f.left, id)
	return f.err
}

func (f *fakeUsers) DeleteUser(_ context.Context, id string) error {
	f.deleted = append(f.deleted, id)
	return nil
}

func TestUpdateMe(t *testing.T) {
	ana := domain.User{Account: accounts.Account{ID: "ana", Email: "ana@example.com", Name: "Ana"}}
	users := newFake(ana)
	c := NewService(users, false)
	bad, long := "de", strings.Repeat("a", accounts.MaxName+1)
	for name, p := range map[string]Profile{"language": {Language: &bad}, "name": {Name: &long}} {
		if _, err := c.UpdateMe(ctx, ana, p); !domain.IsKind(err, domain.ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if users.users["ana"].Name != "Ana" {
		t.Errorf("a refused change saved: %+v", users.users["ana"])
	}
	fr, name := "fr", "  Ana B "
	u, err := c.UpdateMe(ctx, ana, Profile{Name: &name, Language: &fr})
	if err != nil || u.Language != "fr" || u.Name != "Ana B" || users.users["ana"].Name != "Ana B" {
		t.Fatalf("UpdateMe = %+v, %v", u, err)
	}
	// Nil fields stay; the browser's language again is "".
	none := ""
	if u, err = c.UpdateMe(ctx, u, Profile{Language: &none}); err != nil || u.Name != "Ana B" || u.Language != "" {
		t.Errorf("language back to the browser's = %+v, %v", u, err)
	}
	users.err = errors.New("db down")
	if _, err := c.UpdateMe(ctx, u, Profile{Name: &name}); !errors.Is(err, users.err) {
		t.Errorf("store down: %v", err)
	}
}

// Connected to kipitid, a linked account's name and language are kipitid's: its sync would overwrite them here.
func TestUpdateMeAtKipitid(t *testing.T) {
	ana := domain.User{Account: accounts.Account{ID: "ana", Email: "ana@example.com", Name: "Ana"}}
	bo := domain.User{Account: accounts.Account{ID: "bo", Email: "bo@example.com", Name: "Bo"}}
	users := newFake(ana, bo)
	users.identities["ana"] = true
	name := "Ana B"
	if _, err := NewService(users, true).UpdateMe(ctx, ana, Profile{Name: &name}); !errors.Is(err, ErrProfileAtProvider) {
		t.Errorf("linked, connected: %v", err)
	}
	if u, err := NewService(users, true).UpdateMe(ctx, ana, Profile{}); err != nil || u.Name != "Ana" {
		t.Errorf("nothing to change = %+v, %v", u, err)
	}
	if u, err := NewService(users, false).UpdateMe(ctx, ana, Profile{Name: &name}); err != nil || u.Name != name {
		t.Errorf("linked, not connected = %+v, %v", u, err)
	}
	if u, err := NewService(users, true).UpdateMe(ctx, bo, Profile{Name: &name}); err != nil || u.Name != name {
		t.Errorf("not linked, connected = %+v, %v", u, err)
	}
	users.err = errors.New("db down")
	if _, err := NewService(users, true).UpdateMe(ctx, bo, Profile{Name: &name}); !errors.Is(err, users.err) {
		t.Errorf("store down: %v", err)
	}
}

// Connected, deleting an account goes through LeaveUser, which leaves kipitchat for one linked to kipitid (the store
// tells, in its transaction); else the account is deleted.
func TestRepoDeleteUser(t *testing.T) {
	users := newFake()
	for _, connected := range []bool{true, false} {
		if err := (Repo{AccountRepository: users, Connected: connected}).DeleteUser(ctx, "ana"); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(users.left, []string{"ana"}) || !slices.Equal(users.deleted, []string{"ana"}) {
		t.Errorf("left %v, deleted %v", users.left, users.deleted)
	}
}
