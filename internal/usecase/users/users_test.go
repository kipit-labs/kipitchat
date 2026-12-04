package users

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

var ctx = context.Background()

// fakeUsers is the store in memory.
type fakeUsers struct {
	users map[string]domain.User
	err   error
}

func (f *fakeUsers) UpdateProfile(_ context.Context, u domain.User) error {
	if f.err != nil {
		return f.err
	}
	f.users[u.ID] = u
	return nil
}

func TestUpdateMe(t *testing.T) {
	ana := domain.User{Account: accounts.Account{ID: "ana", Email: "ana@example.com", Name: "Ana"}}
	users := &fakeUsers{users: map[string]domain.User{"ana": ana}}
	c := NewService(users)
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
