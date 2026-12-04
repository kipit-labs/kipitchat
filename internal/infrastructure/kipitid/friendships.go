package kipitid

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitid/social"
)

// NoFriendships is the social.Repo the client's puller writes kipitid's friendships to: none are kept. Linking pushes
// no friendship, and the first sync none either.
// shortcut: kipitchat keeps no friendships yet; friendship events are dropped, add a real store when DMs need friends.
type NoFriendships struct{}

var _ social.Repo = NoFriendships{}

func (NoFriendships) GetPerson(context.Context, string) (social.Person, social.Visibility, error) {
	return social.Person{}, "", social.ErrNotFound
}

func (NoFriendships) GetFriendship(context.Context, string, string) (social.Friendship, error) {
	return social.Friendship{}, social.ErrNotFound
}

func (NoFriendships) CreateFriendship(context.Context, social.Friendship) error { return nil }

func (NoFriendships) AcceptFriendship(context.Context, string, string, time.Time) error { return nil }

func (NoFriendships) DeleteFriendship(context.Context, string, string) error { return nil }

func (NoFriendships) ListConnections(context.Context, string) ([]social.Connection, error) {
	return nil, nil
}
