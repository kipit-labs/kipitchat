package domain

import (
	"cmp"
	"context"
)

// Direct is a private conversation with someone: a text channel with no community.
type Direct struct {
	// ChannelID is "" for a friend never opened a conversation with.
	ChannelID string `json:"channel_id"`
	// UserID is the other person, "" once their account is deleted.
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	// Picture is as User.Picture.
	Picture string `json:"picture,omitempty"`
	// Friends is whether they are a friend still: only friends write to each other.
	Friends bool `json:"friends"`
	// Joined is whether they are on kipitchat, not only a person of kipitid's who never signed in here, or left.
	Joined bool `json:"joined"`
	// LastMessageID orders the conversations, "" for none yet.
	LastMessageID string `json:"last_message_id"`
}

// DirectRepository keeps the private conversations.
type DirectRepository interface {
	// Directs are the user's conversations with a message in them, the latest first, then their friends without one.
	Directs(ctx context.Context, userID string) ([]Direct, error)
	// Direct is the conversation of the channel as the user, one of its two, sees it: ErrNotFound for anyone else.
	Direct(ctx context.Context, userID, channelID string) (Direct, error)
	// OpenDirect is the user's conversation with friend other, made in channel id when they have none: ErrNotFound
	// unless they are friends.
	OpenDirect(ctx context.Context, id, userID, other string) (Direct, error)
}

// Room is who gets an event: the people of a community, by its id, or those of a private conversation, by its
// channel's.
func Room(communityID, channelID string) string { return cmp.Or(communityID, channelID) }
