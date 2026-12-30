package domain

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
	"time"
)

// Web Push, as kipitfit's: the browsers a person turned pushes on in, the key the server signs with, what a push
// says.

var (
	ErrPushEndpoint = Coded(ErrInvalid, "push_endpoint_invalid", "not a browser push subscription: an unknown push service or broken keys")
	// ErrPushGone is a sender's answer for a subscription the browser dropped: it is deleted.
	ErrPushGone = errors.New("push subscription gone")
)

// PushSubscription is one browser that receives a person's pushes, while the session that subscribed it lasts.
type PushSubscription struct {
	ID        string    `json:"-"`
	UserID    string    `json:"-"`
	SessionID string    `json:"-"`
	Name      string    `json:"name"`
	Endpoint  string    `json:"endpoint"`
	P256dh    string    `json:"-"`
	Auth      string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
}

// PushMessage is what a notification shows. Tag folds notifications of one thing (a channel) into one.
type PushMessage struct {
	Title string `json:"title"`
	Body  string `json:"body,omitempty"`
	URL   string `json:"url,omitempty"`
	Tag   string `json:"tag,omitempty"`
	// TTL is how long a push service keeps it for a browser it can't reach; 0 for an hour.
	TTL time.Duration `json:"-"`
}

// VAPID is the server's key pair push services know it by, base64url; the public key is the browser's
// applicationServerKey.
type VAPID struct {
	PublicKey  string `json:"publicKey"`
	PrivateKey string `json:"privateKey"`
}

// Push services browsers subscribe with; anything else is refused, so a subscription can't make the server call
// arbitrary URLs.
var pushHosts = []string{
	"fcm.googleapis.com",                // Chrome, Brave, Opera, Samsung
	"jmt17.google.com",                  // Chromium builds
	"updates.push.services.mozilla.com", // Firefox
	".push.apple.com",                   // Safari
	".notify.windows.com",               // Edge
}

// ValidPushEndpoint tells whether a browser's endpoint is a known push service.
func ValidPushEndpoint(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, h := range pushHosts {
		if host == h || strings.HasPrefix(h, ".") && strings.HasSuffix(host, h) {
			return true
		}
	}
	return false
}

// ValidPushKeys tells whether a browser's keys can be encrypted to (RFC 8291): an uncompressed point on P-256 and a
// 16-byte secret, base64url. A broken pair would fail every push.
func ValidPushKeys(p256dh, auth string) bool {
	k, err1 := base64.RawURLEncoding.DecodeString(strings.TrimRight(p256dh, "="))
	a, err2 := base64.RawURLEncoding.DecodeString(strings.TrimRight(auth, "="))
	if err1 != nil || err2 != nil || len(k) != 65 || len(a) != 16 {
		return false
	}
	_, err := ecdh.P256().NewPublicKey(k)
	return err == nil
}

// PushTarget is a browser a message pushes to, with what the push says: the message, where it was written, and the
// recipient's language.
type PushTarget struct {
	Subscription  PushSubscription
	Language      string
	CommunityID   string
	CommunityName string
	ChannelID     string
	ChannelName   string
	AuthorName    string
	Body          string
	// Picture is whether the message has one.
	Picture bool
	// File is the name of its file, "" without one.
	File string
	// Call is a call from AuthorName rather than a message.
	Call bool
	// MissedCall is whether the message is a call of AuthorName's missed.
	MissedCall bool
}

// PushRepository keeps the browsers people get pushes on.
type PushRepository interface {
	// ListPushSubscriptions are the user's browsers whose session lasts (externalOnly: signed in at the provider, as
	// with local sign-in off): those getting pushes.
	ListPushSubscriptions(ctx context.Context, userID string, externalOnly bool) ([]PushSubscription, error)
	// SavePushSubscription replaces the one with the same endpoint (a browser signed into another account moves with
	// it), and keeps the user's keep newest.
	SavePushSubscription(ctx context.Context, s PushSubscription, keep int) error
	DeletePushSubscription(ctx context.Context, userID, endpoint string) error
	// DeletePushEndpoint removes a subscription whoever it belongs to: the push service said it's gone.
	DeletePushEndpoint(ctx context.Context, endpoint string) error
	// PushTargets are the browsers the message pushes to, read now: those, whose session still lasts (as for
	// ListPushSubscriptions), of each member
	// of its community but its author, not banned, who didn't block its author, whose level for its channel (else for the community) is all, or
	// mentions and it mentions them. None for a deleted message.
	PushTargets(ctx context.Context, messageID string, externalOnly bool) ([]PushTarget, error)
	// CallTargets are the browsers callerID's call in the private conversation pushes to, as PushTargets: the other
	// person's, unless they silenced it or either blocked the other.
	CallTargets(ctx context.Context, channelID, callerID string, externalOnly bool) ([]PushTarget, error)
}

// PushSender delivers Web Push messages; subject is who push services may contact (a mailto: or https: URL).
type PushSender interface {
	NewVAPID() (VAPID, error)
	// Send returns ErrPushGone when the browser dropped the subscription.
	Send(ctx context.Context, v VAPID, subject string, s PushSubscription, m PushMessage) error
}
