package domain

import "context"

// Unread is where a person is in a text channel: the last message they read, whether one came after it, and how
// many of those after it mention them.
type Unread struct {
	CommunityID string `json:"community_id"`
	ChannelID   string `json:"channel_id"`
	// LastReadID is "" for a channel never read.
	LastReadID string `json:"last_read_id"`
	Unread     bool   `json:"unread"`
	Mentions   int    `json:"mentions"`
}

// ReadRepository keeps where people are in their channels.
type ReadRepository interface {
	// Unreads are the user's in each text channel of their communities, in the order they joined them and the
	// channels' order.
	Unreads(ctx context.Context, userID string) ([]Unread, error)
	// Unread is the user's in the text channel: ErrNotFound unless they are a member of its community.
	Unread(ctx context.Context, userID, channelID string) (Unread, error)
	// MarkRead has the user, a member of the channel's community still, have read it up to messageID, a message of the
	// channel (ErrNotFound otherwise); a message before the one they read last changes nothing.
	MarkRead(ctx context.Context, userID, channelID, messageID string) error
}
