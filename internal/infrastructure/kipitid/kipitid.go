// Package kipitid is kipitid's world as the accounts module's accounts.Kipitid, over the client module's puller and
// the store.
package kipitid

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// Links is the store's side of kipitid's world: the people the sync made, handed over to accounts linked here.
type Links interface {
	HandOver(ctx context.Context, i accounts.ExternalIdentity) error
	OwedLinks(ctx context.Context) ([]string, error)
	SettleLink(ctx context.Context, userID string) error
	// Leave, Left and Rejoin take kipitchat off kipitid and back.
	Leave(ctx context.Context, issuer, adminID string) error
	Left(ctx context.Context) (bool, error)
	Rejoin(ctx context.Context, issuer string) error
}

type Kipitid struct {
	Puller *client.Puller
	Links
}

var _ accounts.Kipitid[domain.User] = Kipitid{}

// Linked tells kipitid the account is linked (kipitid made the friendships it has: nothing new to push), then pulls: the client pulls only when
// the push merged something, and kipitid's profile must reach the account while its link is still owed.
func (k Kipitid) Linked(ctx context.Context, userID string) error {
	if _, err := k.Puller.Linked(ctx, userID); err != nil {
		return err
	}
	return k.Puller.Sync(ctx)
}

// Synced is kipitid's last sign-out everywhere and ban, as the sync wrote them on u.
func (k Kipitid) Synced(u domain.User) (*time.Time, bool) {
	return u.SessionsRevokedAt, u.KipitidBanned
}
