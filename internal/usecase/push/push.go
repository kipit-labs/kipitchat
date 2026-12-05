// Package push sends people Web Push notifications of the messages their notify levels ask for, as kipitfit does: on
// the browsers they turned pushes on in, in their language, unless a tab of theirs shows the channel.
package push

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const (
	// vapidSetting holds the VAPID key pair, made on first use.
	vapidSetting = "webpush"
	// MaxDevices is how many browsers a person gets pushes on: subscribing one more drops their oldest.
	MaxDevices    = 10
	maxDeviceName = 100
	// Queue is how many messages wait for their pushes at most: past it, a message's pushes are dropped.
	Queue = 1024
	// workers send the queue's pushes, each to at most perMessage browsers at once.
	workers     = 4
	perMessage  = 8
	sendTimeout = 10 * time.Second
	maxBody     = 200
)

// Service sends pushes. Message queues a message's and returns: workers (Run) send them, so neither the hub nor the
// sender waits for a push service.
type Service struct {
	Options
	queue   chan string
	pending sync.WaitGroup // queued and being sent
	dropped atomic.Int64

	mu    sync.Mutex
	vapid *domain.VAPID
}

// Options are what a Service works with.
type Options struct {
	Subs     domain.PushRepository
	Settings domain.SettingRepository
	Sender   domain.PushSender
	// AppURL is who push services may contact: the app's address.
	AppURL string
	// ExternalOnly is local sign-in off: only sessions signed in at the provider get pushes, as only those last.
	ExternalOnly bool
	Log          *slog.Logger
	// Watching is whether a tab of the user's shows the channel: no push then.
	Watching func(userID, channelID string) bool
}

func NewService(o Options) *Service {
	return &Service{Options: o, queue: make(chan string, Queue)}
}

func (s *Service) keys(ctx context.Context) (domain.VAPID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vapid != nil {
		return *s.vapid, nil
	}
	var v domain.VAPID
	raw, err := s.Settings.Setting(ctx, vapidSetting)
	if err != nil {
		return v, err
	}
	if raw == "" || json.Unmarshal([]byte(raw), &v) != nil || v.PrivateKey == "" {
		if v, err = s.Sender.NewVAPID(); err != nil {
			return v, err
		}
		b, _ := json.Marshal(v)
		if err := s.Settings.SetSetting(ctx, vapidSetting, string(b)); err != nil {
			return v, err
		}
	}
	s.vapid = &v
	return v, nil
}

// Devices is the key browsers subscribe with, and my browsers that get pushes.
type Devices struct {
	PublicKey string                    `json:"public_key"`
	Devices   []domain.PushSubscription `json:"devices"`
}

func (s *Service) Devices(ctx context.Context, me string) (Devices, error) {
	v, err := s.keys(ctx)
	if err != nil {
		return Devices{}, err
	}
	ds, err := s.Subs.ListPushSubscriptions(ctx, me, s.ExternalOnly)
	if ds == nil {
		ds = []domain.PushSubscription{}
	}
	return Devices{PublicKey: v.PublicKey, Devices: ds}, err
}

// Subscription is the browser's PushSubscription.toJSON(), and a name to tell devices apart.
type Subscription struct {
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
	// ExpirationTime comes with the rest; push services give none in practice, and a gone one is dropped anyway.
	ExpirationTime *int64 `json:"expirationTime"`
	Keys           struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// Subscribe has my browser get my pushes while session, the one it is signed in with, lasts. My oldest browser past
// MaxDevices stops getting them.
func (s *Service) Subscribe(ctx context.Context, me, session string, in Subscription) error {
	if !domain.ValidPushEndpoint(in.Endpoint) || !domain.ValidPushKeys(in.Keys.P256dh, in.Keys.Auth) {
		return domain.ErrPushEndpoint
	}
	name := strings.TrimSpace(in.Name)
	if utf8.RuneCountInString(name) > maxDeviceName {
		name = string([]rune(name)[:maxDeviceName])
	}
	return s.Subs.SavePushSubscription(ctx, domain.PushSubscription{UserID: me, SessionID: session, Name: name, Endpoint: in.Endpoint,
		P256dh: in.Keys.P256dh, Auth: in.Keys.Auth}, MaxDevices)
}

func (s *Service) Unsubscribe(ctx context.Context, me, endpoint string) error {
	return s.Subs.DeletePushSubscription(ctx, me, endpoint)
}

// Message queues the pushes of a message just sent, and returns at once. With Queue messages waiting already, its
// pushes are dropped: the message and its unreads are stored, only the notification is lost.
func (s *Service) Message(id string) {
	if s == nil { // the API's tests run without pushes
		return
	}
	s.pending.Add(1)
	select {
	case s.queue <- id:
	default:
		s.pending.Done()
		s.Log.Warn("push queue full: a message's pushes dropped", "message", id, "dropped", s.dropped.Add(1))
	}
}

// Run sends the queue's pushes until ctx ends; then the messages still queued push nothing.
func (s *Service) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				select {
				case id := <-s.queue:
					if ctx.Err() == nil {
						s.send(ctx, id)
					}
					s.pending.Done()
				case <-ctx.Done():
					return
				}
			}
		})
	}
	wg.Wait()
	for {
		select {
		case <-s.queue:
			s.pending.Done()
		default:
			return
		}
	}
}

// Wait returns once the messages queued so far are pushed.
func (s *Service) Wait() { s.pending.Wait() }

// send pushes message id to its targets, read now (membership, levels, sessions), but those watching its channel.
// Failures are logged; browsers gone from their push service are forgotten.
func (s *Service) send(ctx context.Context, id string) {
	targets, err := s.Subs.PushTargets(ctx, id, s.ExternalOnly)
	if err != nil || len(targets) == 0 {
		if err != nil {
			s.Log.Error("push targets", "err", err)
		}
		return
	}
	v, err := s.keys(ctx)
	if err != nil {
		s.Log.Error("push keys", "err", err)
		return
	}
	slots := make(chan struct{}, perMessage)
	var wg sync.WaitGroup
	for _, t := range targets {
		if s.Watching(t.Subscription.UserID, t.ChannelID) {
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			ctx, cancel := context.WithTimeout(ctx, sendTimeout)
			defer cancel()
			err := s.Sender.Send(ctx, v, s.AppURL, t.Subscription, notice(t))
			switch {
			case domain.IsKind(err, domain.ErrPushGone):
				_ = s.Subs.DeletePushEndpoint(ctx, t.Subscription.Endpoint)
			case err != nil:
				s.Log.Warn("push", "device", t.Subscription.Name, "err", err)
			}
		})
	}
	wg.Wait()
}

// notice is what a push of t's message says, in the recipient's language: who wrote where, and the start of the
// message. One notification per channel: the next replaces it.
func notice(t domain.PushTarget) domain.PushMessage {
	where := "#" + t.ChannelName + " · " + t.CommunityName
	title := t.AuthorName + " in " + where
	if t.Language == "fr" {
		title = t.AuthorName + " dans " + where
	}
	return domain.PushMessage{Title: title, Body: excerpt(t.Body), URL: "/c/" + t.CommunityID + "/" + t.ChannelID, Tag: "channel-" + t.ChannelID}
}

func excerpt(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= maxBody {
		return s
	}
	return string([]rune(s)[:maxBody-1]) + "…"
}
