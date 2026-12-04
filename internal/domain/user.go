package domain

import (
	"context"

	"github.com/kipit-labs/kipitid/accounts"
)

// User is an account, the accounts module's: kipitchat adds no field of its own yet. It goes to its owner and to
// admins whole: private fields are `json:"-"`.
type User struct {
	accounts.Account
}

// UserRepository keeps what is kipitchat's own of the accounts; the rest is the accounts module's Repo.
type UserRepository interface {
	// UpdateProfile saves u's name and language.
	UpdateProfile(ctx context.Context, u User) error
}

// AccountRepository is the store whole: the accounts module's Repo and kipitchat's own of the accounts.
type AccountRepository interface {
	accounts.Repo[User]
	UserRepository
}

// SettingRepository keeps the server's own values, such as the key signing device cookies.
type SettingRepository interface {
	Setting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, value string) error
}
