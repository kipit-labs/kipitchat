package domain

import (
	"context"
	"time"
)

// Message is a post in a text channel. Deleting one keeps its row with an empty body, so the replies to it still
// point somewhere and say it is gone.
type Message struct {
	ID          string `json:"id"`
	ChannelID   string `json:"channel_id"`
	CommunityID string `json:"community_id"`
	// AuthorID is "" once the author's account is deleted: their messages are emptied then.
	AuthorID   string `json:"author_id"`
	AuthorName string `json:"author_name"`
	// AuthorPicture and AuthorAvatarID are as User's.
	AuthorPicture  string `json:"author_picture,omitempty"`
	AuthorAvatarID string `json:"author_avatar_id,omitempty"`
	// Nonce is the sender's key for the message: sending again with it gives the same message, not a second one.
	Nonce string `json:"-"`
	// Body is "" for a GIF message and a missed call, maybe for one with a picture or a file, and once deleted.
	Body    string   `json:"body"`
	GIF     *GIF     `json:"gif"`
	Picture *Picture `json:"picture"`
	File    *File    `json:"file"`
	// MissedCall says it is no message written, but a call of its author's the other person of the conversation missed.
	MissedCall bool `json:"missed_call,omitempty"`
	// Preview is of the page its first link leads to, nil without one.
	Preview *Preview `json:"preview"`
	ReplyTo *Reply   `json:"reply_to"`
	// Reactions are oldest first.
	Reactions []Reaction `json:"reactions,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	EditedAt  *time.Time `json:"edited_at"`
	DeletedAt *time.Time `json:"-"`
	// Mentioned and Unmentioned are who the write that returns the message newly mentions, and no longer does: the
	// people its mention counts change for. Their own business: never sent to the others.
	Mentioned   []string `json:"-"`
	Unmentioned []string `json:"-"`
	// Link is the link the write that returns the message gave it, to preview; "" when it has none, or had it already.
	Link string `json:"-"`
}

// Reaction is a person's emoji on a message: one of each at most.
type Reaction struct {
	Emoji  string `json:"emoji"`
	UserID string `json:"user_id"`
	Name   string `json:"name"`
}

// Reply is what a message shows of the one it replies to: its start, or that it was deleted.
type Reply struct {
	ID             string `json:"id"`
	AuthorID       string `json:"author_id"`
	AuthorName     string `json:"author_name"`
	AuthorPicture  string `json:"author_picture,omitempty"`
	AuthorAvatarID string `json:"author_avatar_id,omitempty"`
	Body           string `json:"body"`
	Deleted        bool   `json:"deleted"`
	// GIF says the message replied to is a GIF.
	GIF bool `json:"gif"`
	// Picture says the message replied to has a picture.
	Picture bool `json:"picture"`
	// File is the name of its file, "" without one.
	File string `json:"file"`
	// MissedCall says it replies to a missed call.
	MissedCall bool `json:"missed_call,omitempty"`
}

// MessageRepository keeps the messages. Each call names the channel, and who asks: a message of another channel is not
// found, nor is one of a channel they aren't in.
type MessageRepository interface {
	PreviewRepository
	// CreateMessage saves m, replying to m.ReplyTo.ID if set, mentioning those of mentioned still members who didn't block its author, whom it
	// returns, and read by its author unless it is a missed call; ErrConflict when its author already sent one there with its nonce, ErrNotFound when they are no longer in the channel. The file it holds
	// is its own from then on: ErrNotFound when it was to be removed already (PictureRepository).
	CreateMessage(ctx context.Context, m Message, mentioned []string) ([]string, error)
	// Message is the message id of the channel, a deleted one too.
	Message(ctx context.Context, me, channelID, id string) (Message, error)
	// SavedMessage is Message whoever asks: only for what a write just saved, to tell the channel of it though its author
	// is no longer in. ErrNotFound once deleted.
	SavedMessage(ctx context.Context, channelID, id string) (Message, error)
	// MessageByNonce is the message the author, in the channel still, sent there with nonce.
	MessageByNonce(ctx context.Context, authorID, channelID, nonce string) (Message, error)
	// Messages are the channel's that aren't deleted, oldest first: the limit newest before before ("" for the
	// newest), or with after the limit oldest after it.
	Messages(ctx context.Context, me, channelID, before, after string, limit int) ([]Message, error)
	// SearchMessages are the messages of room (Room) whose text has every word of q, the last one maybe only begun,
	// whatever their case and accents, newest first: limit of them, those sent before message before ("" for the newest).
	// None when me isn't in room, or not in the channel of before.
	SearchMessages(ctx context.Context, me, room, q, before string, limit int) ([]Message, error)
	// EditMessage has by, its author and a member of the community still, change its body and its mentions to those of
	// mentioned still members: ErrNotFound otherwise, for a deleted message too. It returns who it newly mentions and
	// who it no longer does.
	EditMessage(ctx context.Context, channelID, id, by, body string, mentioned []string) (added, removed []string, err error)
	// DeleteMessage has by, its author still a member or an admin of the community, empty it and take its mentions
	// away, returning whose: ErrNotFound otherwise, for a deleted message too.
	DeleteMessage(ctx context.Context, channelID, id, by string) (removed []string, err error)
	// AddReaction has by, in the channel still, react to the message with emoji: added is false when they had already,
	// ErrConflict when it has limit reactions, ErrNotFound for a deleted one.
	AddReaction(ctx context.Context, channelID, id, by, emoji string, limit int) (added bool, err error)
	// RemoveReaction takes the emoji of by, in the channel still, off the message: removed is false when there was none.
	RemoveReaction(ctx context.Context, channelID, id, by, emoji string) (removed bool, err error)
}
