// Package ws is the WebSocket: one per signed-in tab, and the hub that sends each event to the members of its
// community online. Nothing goes through it that isn't stored: a client that missed events refetches over HTTP.
package ws

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/voice"
)

// Event types the server sends.
const (
	Hello         = "hello"
	MessageNew    = "message.new"
	MessageEdit   = "message.edit"
	MessageDelete = "message.delete"
	// MessageReact is a reaction added to a message (on), or taken back.
	MessageReact = "message.react"
	// MessagePreview is a message's link preview, once its page is read, or null once taken away.
	MessagePreview = "message.preview"
	Typing         = "typing"
	// Focus, from a tab, is the channel it shows while visible ("" for none): its person gets no push of it.
	Focus        = "focus"
	MemberRemove = "member.remove"
	// Read is where a person is in a channel, to their sockets, after one of them read it.
	Read = "read"
	// Mention tells a person, on their sockets, that a message mentions them (on) or no longer does.
	Mention = "mention"
	// Friends tells both people of a friendship that it changed: asked, accepted or gone.
	Friends = "friends"
	// Channels tells a person that the channels they are in changed, one of them or which they are: fetch them again.
	Channels = "channels"
	Error    = "error"

	// Voice frames from a client, for the call of its socket.
	VoiceJoin      = "voice.join"
	VoiceAnswer    = "voice.answer"
	VoiceCandidate = "voice.candidate"
	VoiceMute      = "voice.mute"
	VoiceLeave     = "voice.leave"
	// VoiceDecline turns down the call ringing in a private conversation.
	VoiceDecline = "voice.decline"
	// VoiceOffer and VoiceEnd go to the socket of a call: the SFU's offer, and the call ending without it asking.
	VoiceOffer = "voice.offer"
	VoiceEnd   = "voice.end"
	// VoiceState and VoiceLeft go to those in the channel, or a conversation's two: someone joining or changing, someone leaving.
	VoiceState = "voice.state"
	VoiceLeft  = "voice.left"

	// Screen frames from a client, for the screen its call shares or watches: ScreenShare and ScreenWatch open them, under a
	// number of the client's, which every other screen frame carries, either way.
	ScreenShare     = "screen.share"
	ScreenWatch     = "screen.watch"
	ScreenAnswer    = "screen.answer"
	ScreenCandidate = "screen.candidate"
	ScreenStop      = "screen.stop"
	// ScreenOffer and ScreenEnd go to that client: the SFU's offer, and the screen ending without it asking, with a code
	// unless whoever shared it stopped.
	ScreenOffer = "screen.offer"
	ScreenEnd   = "screen.end"
)

var (
	ErrTooManySockets = domain.Coded(domain.ErrLimited, "too_many_sockets", "too many tabs open: close one")
	// errInvalidFrame answers a frame the server doesn't take.
	errInvalidFrame = domain.Coded(domain.ErrInvalid, "invalid_frame", "the server doesn't take this frame")
)

// Frame is what goes over the socket, either way.
type Frame struct {
	T string `json:"t"`
	D any    `json:"d"`
}

// Options are what the hub asks of the app, and its limits.
type Options struct {
	// Authenticate is the name, picture and avatar id of the person a session token still signs in, now; an error of kind
	// domain.ErrUnauthorized when it no longer does. It must not count as the person using the session.
	Authenticate func(ctx context.Context, token string) (name, picture, avatarID string, err error)
	// Audience are the people of a room, a community or a channel by its id: only they get its events.
	Audience func(ctx context.Context, room string) ([]string, error)
	// Typing is the channel me types in, an error when me may not.
	Typing func(ctx context.Context, me, channelID string) (domain.Channel, error)
	Log    *slog.Logger
	// Voice takes the voice frames; nil, they're refused.
	Voice *voice.Service

	// PerUser is how many sockets a user may hold at once (8), one per tab.
	PerUser int
	// Buffer is how many events a socket holds while its client reads (64): a client slower than that is dropped.
	Buffer int
	// ReadLimit is the biggest frame a client may send, in bytes (4096), but a voice answer (answerLimit).
	ReadLimit int64
	// Heartbeat is how often the server pings each client and checks its session (30 s); a client that hasn't
	// answered a ping in Heartbeat is dropped.
	Heartbeat time.Duration
}

// Hub knows each user's sockets.
type Hub struct {
	o Options
	// order makes events go out one at a time, each to the audience it read: someone removed meanwhile gets their
	// member.remove after the events that were still theirs, and nothing after it.
	order sync.Mutex
	mu    sync.Mutex
	users map[string]map[*conn]struct{}
}

func New(o Options) *Hub {
	o.PerUser = cmpOr(o.PerUser, 8)
	o.Buffer = cmpOr(o.Buffer, 64)
	o.ReadLimit = cmpOr(o.ReadLimit, 4096)
	o.Heartbeat = cmpOr(o.Heartbeat, 30*time.Second)
	if o.Log == nil {
		o.Log = slog.Default()
	}
	return &Hub{o: o, users: map[string]map[*conn]struct{}{}}
}

func cmpOr[T comparable](v, def T) T {
	var zero T
	if v == zero {
		return def
	}
	return v
}

// full is whether the user holds PerUser sockets already.
func (h *Hub) full(user string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.users[user]) >= h.o.PerUser
}

// add counts c among its user's sockets, unless they hold PerUser already.
func (h *Hub) add(c *conn) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	cs := h.users[c.user]
	if len(cs) >= h.o.PerUser {
		return false
	}
	if cs == nil {
		cs = map[*conn]struct{}{}
		h.users[c.user] = cs
	}
	cs[c] = struct{}{}
	return true
}

func (h *Hub) remove(c *conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.users[c.user], c)
	if len(h.users[c.user]) == 0 {
		delete(h.users, c.user)
	}
}

// focus notes the channel c's tab shows.
func (h *Hub) focus(c *conn, channelID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c.focus = channelID
}

// Watching is whether a tab of the user's shows the channel, visible: a push of it would tell them nothing new.
func (h *Hub) Watching(user, channelID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.users[user] {
		if c.focus == channelID {
			return true
		}
	}
	return false
}

// Count is how many sockets are open.
func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, cs := range h.users {
		n += len(cs)
	}
	return n
}

// Publish sends the event to the people of the room (Options.Audience) online but except: who they are is read now, so someone who
// left, was kicked or banned gets nothing more of it.
func (h *Hub) Publish(ctx context.Context, room, t string, d any, except string) {
	h.publish(ctx, room, t, d, func(user string) bool { return user != except })
}

// PublishTo is Publish to those of users alone who are in the room.
func (h *Hub) PublishTo(ctx context.Context, room, t string, d any, users []string) {
	if len(users) == 0 {
		return
	}
	to := make(map[string]bool, len(users)) // up to the whole room, for @everyone
	for _, u := range users {
		to[u] = true
	}
	h.publish(ctx, room, t, d, func(user string) bool { return to[user] })
}

func (h *Hub) publish(ctx context.Context, room, t string, d any, to func(user string) bool) {
	h.order.Lock()
	defer h.order.Unlock()
	ids, err := h.o.Audience(ctx, room)
	if err != nil {
		h.o.Log.Error("hub: audience", "room", room, "err", err)
		return
	}
	b := encode(t, d)
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, id := range ids {
		if !to(id) {
			continue
		}
		for c := range h.users[id] {
			c.send(b)
		}
	}
}

// Preview tells m's channel its link preview, nil for none any more.
func (h *Hub) Preview(ctx context.Context, m domain.Message, p *domain.Preview) {
	h.Publish(ctx, m.ChannelID, MessagePreview, map[string]any{"id": m.ID, "channel_id": m.ChannelID, "community_id": m.CommunityID, "preview": p}, "")
}

// ToUser sends the event to every socket of the user's.
func (h *Hub) ToUser(user, t string, d any) {
	h.order.Lock()
	defer h.order.Unlock()
	b := encode(t, d)
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.users[user] {
		c.send(b)
	}
}

func encode(t string, d any) []byte {
	b, _ := json.Marshal(Frame{T: t, D: d}) // the app's own values: they encode
	return b
}

// Recheck closes the sockets of these users whose session ended: kipitid banned, signed out or deleted them. The
// heartbeat checks each socket too, later.
func (h *Hub) Recheck(ctx context.Context, userIDs []string) {
	h.mu.Lock()
	var some []*conn
	for _, id := range userIDs {
		for c := range h.users[id] {
			some = append(some, c)
		}
	}
	h.mu.Unlock()
	for _, c := range some {
		c.checkSession(ctx)
	}
}
