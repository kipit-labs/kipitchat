package domain

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
)

// User is an account, the accounts module's, with what kipitid's sync writes on it. It goes to its owner and to
// admins whole: private fields are `json:"-"`.
type User struct {
	accounts.Account
	// SessionsRevokedAt is kipitid's last sign-out everywhere of the user, nil for none: a sign-in it made before
	// starts no session. KipitidBanned is kipitid's ban: no sign-in starts one, and the sessions from before hold no
	// more. Both come from kipitid's sync.
	SessionsRevokedAt *time.Time `json:"-"`
	KipitidBanned     bool       `json:"-"`
	// Picture is the version of their picture at kipitid, which serves it; "" for none.
	Picture string `json:"picture,omitempty"`
	// AvatarID is their id at kipitid, which their generated avatar is drawn from, the same in every app; "" for an account
	// that isn't kipitid's, drawn from its ID. Never another provider's subject: it may be an email, and others see this.
	AvatarID string `json:"avatarId,omitempty"`
}

// UserRepository keeps what is kipitchat's own of the accounts; the rest is the accounts module's Repo.
type UserRepository interface {
	// UpdateProfile saves u's name and language.
	UpdateProfile(ctx context.Context, u User) error
	// ListIdentities are the user's identities at the sign-in provider.
	ListIdentities(ctx context.Context, userID string) ([]accounts.ExternalIdentity, error)
	// LeaveUser deletes everything of the user's as deleting the account does, but what kipitid owns: their user
	// stays, not on kipitchat anymore, with their name and identity. An account with no identity is deleted.
	// ErrConflict for the last admin, as DeleteUser.
	LeaveUser(ctx context.Context, id string) error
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
