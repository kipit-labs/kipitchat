package main

import (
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
	const issuer = "https://id.example.com"
	accountstest.RunKipitid(t, func(t *testing.T) accountstest.KipitidFixture[domain.User] {
		st, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "kipitchat.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.Close() })
		return accountstest.KipitidFixture[domain.User]{
			Fixture: accountstest.Fixture[domain.User]{Repo: users.Repo{AccountRepository: st, Connected: true},
				Account: func(u *domain.User) *accounts.Account { return &u.Account }, Issuer: issuer},
			Kipitid: kipitid.Kipitid{Links: st},
			Sync: func(t *testing.T, subject, name string) domain.User {
				t.Helper()
				p := st.People(issuer)
				if err := p.UpsertUser(t.Context(), kipitidclient.User{Subject: subject, Name: name}); err != nil {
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
			}}
	})
}
