package kipitid

import (
	"context"
	"errors"
	"slices"

	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// ErrNotLinked is a friend request from or to an account made here and never linked to kipitid, which keeps the friends.
var ErrNotLinked = domain.Coded(domain.ErrConflict, "friend_not_linked", "friends are kipitid's: one of you hasn't signed in with it")

// Friends is kipitid's friends service, which tells an account kipitid doesn't know from nobody.
type Friends struct {
	*client.Friends
	People client.People
}

func (f Friends) AddFriend(ctx context.Context, viewerID, otherID string) (social.Relation, error) {
	for _, id := range []string{viewerID, otherID} {
		if _, err := f.People.Subject(ctx, id); !errors.Is(err, social.ErrNotFound) {
			continue // another failure comes back from AddFriend
		}
		if _, err := f.Profile(ctx, viewerID, id); err != nil {
			return "", err
		}
		return "", ErrNotLinked
	}
	return f.Friends.AddFriend(ctx, viewerID, otherID)
}

// RemoveFriend ends here a friendship kipitid doesn't know: one with an account that didn't link again since kipitchat
// came back to kipitid.
func (f Friends) RemoveFriend(ctx context.Context, viewerID, otherID string) error {
	if f.here(ctx, viewerID, otherID) {
		return f.Service.RemoveFriend(ctx, viewerID, otherID)
	}
	return f.Friends.RemoveFriend(ctx, viewerID, otherID)
}

// Block is kept here when kipitid doesn't know one of the two; linking them sends it.
func (f Friends) Block(ctx context.Context, viewerID, otherID string) error {
	if f.here(ctx, viewerID, otherID) {
		return f.Service.Block(ctx, viewerID, otherID)
	}
	return f.Friends.Block(ctx, viewerID, otherID)
}

func (f Friends) Unblock(ctx context.Context, viewerID, otherID string) error {
	if f.here(ctx, viewerID, otherID) {
		return f.Service.Unblock(ctx, viewerID, otherID)
	}
	return f.Friends.Unblock(ctx, viewerID, otherID)
}

// here is whether kipitid doesn't know one of the two, so only kipitchat can keep what is between them.
func (f Friends) here(ctx context.Context, ids ...string) bool {
	return slices.ContainsFunc(ids, func(id string) bool {
		_, err := f.People.Subject(ctx, id)
		return errors.Is(err, social.ErrNotFound)
	})
}
