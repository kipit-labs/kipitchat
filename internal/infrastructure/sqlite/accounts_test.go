package sqlite

import (
	"testing"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountstest"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

func fixture(t *testing.T) accountstest.Fixture[domain.User] {
	return accountstest.Fixture[domain.User]{Repo: newStore(t), Account: func(u *domain.User) *accounts.Account { return &u.Account },
		Issuer: idp}
}

// The store passes the accounts module's contract, as every app's store does.
func TestAccountsContract(t *testing.T) {
	accountstest.Run(t, fixture)
}
