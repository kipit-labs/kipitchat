package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountstest"
	kipitidclient "github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/kipitid"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitchat/internal/usecase/users"
)

// The Repo wire hands the accounts module connected to kipitid passes the module's contract for an app whose home
// provider is kipitid: deleting a linked account leaves kipitchat, and the last admin stays, linked or not.
func TestAccountsKipitidContract(t *testing.T) {
	t.Parallel()
	const issuer = "https://id.example.com"
	accountstest.RunKipitid(t, func(t *testing.T) accountstest.KipitidFixture[domain.User] {
		st, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "kipitchat.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.Close() })
		p := st.People(issuer)
		// A sync bringing one person, as the puller writes it: them, then the cursor.
		pull := func(ctx context.Context, subject, name string) error {
			if err := p.UpsertUser(ctx, kipitidclient.User{Subject: subject, Name: name}); err != nil {
				return err
			}
			return p.SetCursor(ctx, kipitidclient.Cursor{Epoch: "e1", Seq: 1})
		}
		return accountstest.KipitidFixture[domain.User]{
			Fixture: accountstest.Fixture[domain.User]{Repo: users.Repo{AccountRepository: st, Connected: true},
				Account: func(u *domain.User) *accounts.Account { return &u.Account }, Issuer: issuer},
			Kipitid: kipitid.Kipitid{Links: st},
			Sync: func(t *testing.T, subject, name string) domain.User {
				t.Helper()
				if err := pull(t.Context(), subject, name); err != nil {
					t.Fatal(err)
				}
				id, err := p.UserID(t.Context(), subject)
				if err != nil {
					t.Fatal(err)
				}
				u, err := st.GetUser(t.Context(), id)
				if err != nil {
					t.Fatal(err)
				}
				return u
			},
			Pull: func(t *testing.T, subject, name string) error { return pull(t.Context(), subject, name) },
			Connected: func(t *testing.T) bool {
				t.Helper()
				cur, err := p.Cursor(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				return cur != (kipitidclient.Cursor{})
			},
			Ban: func(t *testing.T, id string) {
				t.Helper()
				subject, err := p.Subject(t.Context(), id)
				if err == nil {
					err = p.UpsertUser(t.Context(), kipitidclient.User{Subject: subject, Name: subject, Banned: true})
				}
				if err != nil {
					t.Fatal(err)
				}
			}}
	})
}
