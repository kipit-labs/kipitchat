package domain

import "context"

// Unread is where a person is in a text channel: the last message they read, whether one came after it, and how
// many of those after it mention them. Messages of someone they blocked are neither.
type Unread struct {
	CommunityID string `json:"community_id"`
	ChannelID   string `json:"channel_id"`
	// LastReadID is "" for a channel never read.
	LastReadID string `json:"last_read_id"`
	Unread     bool   `json:"unread"`
	Mentions   int    `json:"mentions"`
	// Notify is the person's level for the channel, "" to follow the community's.
	Notify NotifyLevel `json:"notify"`
}

// NotifyLevel is what pushes to a person from a channel or a community: every message, only what mentions them (the
// default), or nothing. It touches no badge: unreads and mentions show whatever the level.
type NotifyLevel string

const (
	NotifyAll      NotifyLevel = "all"
	NotifyMentions NotifyLevel = "mentions"
	NotifyNone     NotifyLevel = "none"
)

// Valid is whether l is one of the three levels.
func (l NotifyLevel) Valid() bool { return l == NotifyAll || l == NotifyMentions || l == NotifyNone }

// ErrInvalidNotify answers a level that isn't one.
var ErrInvalidNotify = Coded(ErrInvalid, "invalid_notify_level", "a notify level is all, mentions or none")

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
	// SetChannelNotify sets the user's level for the channel, "" for the community's: ErrNotFound unless they are a
	// member of its community.
	SetChannelNotify(ctx context.Context, userID, channelID string, level NotifyLevel) error
}
