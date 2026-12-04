package sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const idp = "https://id.example.com"

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "kipitchat.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// kipitchat's own profile on the accounts.
func TestUpdateProfile(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	u, err := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "a@b.c", Name: "A", PasswordHash: "h"}})
	if err != nil {
		t.Fatal(err)
	}
	u.Name, u.Language, u.PasswordHash = "Al", "fr", "not saved"
	if err := s.UpdateProfile(ctx, u); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetUserByEmail(ctx, "a@b.c")
	if err != nil || got.Name != "Al" || got.Language != "fr" || got.PasswordHash != "h" || !got.CreatedAt.Equal(u.CreatedAt) {
		t.Fatalf("read back %+v, %v", got, err)
	}
	if err := s.UpdateProfile(ctx, domain.User{Account: accounts.Account{ID: "nope"}}); !domain.IsKind(err, domain.ErrNotFound) {
		t.Fatalf("UpdateProfile(unknown): err = %v, want ErrNotFound", err)
	}
}

func TestSettings(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	if v, err := s.Setting(ctx, "k"); err != nil || v != "" {
		t.Fatalf("unset = %q, %v", v, err)
	}
	for _, want := range []string{"one", "two"} {
		if err := s.SetSetting(ctx, "k", want); err != nil {
			t.Fatal(err)
		}
		if v, err := s.Setting(ctx, "k"); err != nil || v != want {
			t.Errorf("Setting = %q, %v, want %q", v, err, want)
		}
	}
}
