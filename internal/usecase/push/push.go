// Package push sends people Web Push notifications of the messages their notify levels ask for, as kipitfit does: on
// the browsers they turned pushes on in, in their language, unless a tab of theirs shows the channel.
package push

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const (
	// MaxDevices is how many browsers a person gets pushes on: subscribing one more drops their oldest.
	MaxDevices    = 10
	maxDeviceName = 100
	// Queue is how many messages wait for their pushes at most: past it, a message's pushes are dropped.
	Queue = 1024
	// callTTL is how long a call is worth a push: about as long as it rings.
	callTTL = 45 * time.Second
	// workers send the queue's pushes, each to at most perMessage browsers at once.
	workers     = 4
	perMessage  = 8
	sendTimeout = 10 * time.Second
	// messageTimeout bounds a message's whole fan-out: what isn't sent by then isn't.
	messageTimeout = time.Minute
	// recheck is how many browsers are pushed before the targets are read again: a kick, ban or delete midway stops
	// the rest.
	recheck = 100
	maxBody = 200
)

// Service sends pushes. Message queues a message's and returns: workers (Run) send them, so neither the hub nor the
// sender waits for a push service.
type Service struct {
	Options
	queue   chan job
	pending sync.WaitGroup // queued and being sent
	dropped atomic.Int64
	// qmu orders Message and Run's end: once stopped, nothing is queued that Wait would wait for.
	qmu     sync.Mutex
	stopped bool
	hosts   breaker
	// timeout and deadline are sendTimeout and messageTimeout, shorter in tests.
	timeout, deadline time.Duration

	mu    sync.Mutex
	vapid *domain.VAPID
}

// Options are what a Service works with.
type Options struct {
	Subs     domain.PushRepository
	Settings domain.SettingRepository
	Sender   domain.PushSender
	// Secrets seals the VAPID private key as stored (KIPITCHAT_SECRET_KEY); nil keeps it plain.
	Secrets accounts.Secrets
	// AppURL is who push services may contact (the VAPID subject), when https.
	AppURL string
	// ExternalOnly is local sign-in off: only sessions signed in at the provider get pushes, as only those last.
	ExternalOnly bool
	Log          *slog.Logger
	// Watching is whether a tab of the user's shows the channel: no push then.
	Watching func(userID, channelID string) bool
}

func NewService(o Options) *Service {
	return &Service{Options: o, queue: make(chan job, Queue), timeout: sendTimeout, deadline: messageTimeout}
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

// job is what to push: a message, or caller's call in a private conversation.
type job struct{ message, channel, caller string }

func (s *Service) targets(ctx context.Context, j job) ([]domain.PushTarget, error) {
	if j.caller != "" {
		return s.Subs.CallTargets(ctx, j.channel, j.caller, s.ExternalOnly)
	}
	return s.Subs.PushTargets(ctx, j.message, s.ExternalOnly)
}

// Call queues the pushes of caller calling the other person of the conversation, as Message does a message's.
func (s *Service) Call(channelID, caller string) { s.add(job{channel: channelID, caller: caller}) }

// Message queues the pushes of a message just sent, and returns at once. With Queue messages waiting already, the
// oldest's pushes are dropped: that message and its unreads are stored, only the notification is lost, and the newest
// is the one people wait for. Once Run has stopped, Message queues nothing.
func (s *Service) Message(id string) { s.add(job{message: id}) }

func (s *Service) add(j job) {
	if s == nil { // the API's tests run without pushes
		return
	}
	s.qmu.Lock()
	defer s.qmu.Unlock()
	if s.stopped {
		return
	}
	s.pending.Add(1)
	select {
	case s.queue <- j:
		return
	default:
	}
	select {
	case old := <-s.queue:
		s.pending.Done()
		s.Log.Warn("push queue full: a message's pushes dropped", "message", old.message, "dropped", s.dropped.Add(1))
	default: // a worker took it meanwhile
	}
	s.queue <- j // only add adds, under qmu: there is room now
}

// Run sends the queue's pushes until ctx ends; then the messages still queued push nothing.
func (s *Service) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				select {
				case j := <-s.queue:
					if ctx.Err() == nil {
						s.send(ctx, j)
					}
					s.pending.Done()
				case <-ctx.Done():
					return
				}
			}
		})
	}
	wg.Wait()
	s.qmu.Lock()
	defer s.qmu.Unlock()
	s.stopped = true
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

// send pushes j to its targets, read now (membership, levels, sessions) and again every recheck browsers,
// but those watching its channel, within messageTimeout. Failures are logged; browsers gone from their push service are
// forgotten, push services failing again and again skipped for a while.
func (s *Service) send(ctx context.Context, j job) {
	ctx, cancel := context.WithTimeout(ctx, s.deadline)
	defer cancel()
	targets, err := s.targets(ctx, j)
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
	defer wg.Wait()
	for len(targets) > 0 {
		n := min(recheck, len(targets))
		for _, t := range targets[:n] {
			if s.Watching(t.Subscription.UserID, t.ChannelID) {
				continue
			}
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				s.Log.Warn("push: a message's fan-out took too long, the rest skipped", "message", j.message)
				return
			}
			if !s.hosts.allow(t.Subscription.Endpoint) {
				<-slots
				continue
			}
			wg.Go(func() {
				defer func() { <-slots }()
				s.push(ctx, v, t)
			})
		}
		if targets = targets[n:]; len(targets) > 0 {
			if targets, err = s.still(ctx, j, targets); err != nil {
				s.Log.Error("push targets", "err", err)
				return
			}
		}
	}
}

// still is which of rest j still pushes to: who was kicked or banned, signed out or muted it since, or the
// message deleted, gets nothing more.
func (s *Service) still(ctx context.Context, j job, rest []domain.PushTarget) ([]domain.PushTarget, error) {
	now, err := s.targets(ctx, j)
	if err != nil {
		return nil, err
	}
	keep := make(map[string]bool, len(now))
	for _, t := range now {
		keep[t.Subscription.Endpoint] = true
	}
	return slices.DeleteFunc(rest, func(t domain.PushTarget) bool { return !keep[t.Subscription.Endpoint] }), nil
}

// push sends t its push within s.timeout, and counts how its push service did.
func (s *Service) push(ctx context.Context, v domain.VAPID, t domain.PushTarget) {
	sctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	err := s.Sender.Send(sctx, v, subject(s.AppURL), t.Subscription, notice(t))
	gone := domain.IsKind(err, domain.ErrPushGone)
	// out of the message's time is no fault of the push service's
	if s.hosts.record(t.Subscription.Endpoint, err != nil && !gone && ctx.Err() == nil) {
		s.Log.Warn("push service failing: skipped for a while", "host", host(t.Subscription.Endpoint), "for", breakFor)
	}
	switch {
	case gone:
		_ = s.Subs.DeletePushEndpoint(context.WithoutCancel(ctx), t.Subscription.Endpoint)
	case err != nil:
		s.Log.Warn("push", "device", t.Subscription.Name, "err", err)
	}
}

// subject is who push services may contact: the app's https address. Apple refuses an http one, and an http app runs
// on localhost only (browsers push to secure contexts), so it gives a placeholder address instead.
func subject(appURL string) string {
	if strings.HasPrefix(appURL, "https://") {
		return appURL
	}
	return "mailto:push@kipitchat.invalid"
}

// notice is what a push of t's message says, in the recipient's language: who wrote where, only who in a private
// conversation, and the start of the message. One notification per channel: the next replaces it.
func notice(t domain.PushTarget) domain.PushMessage {
	if t.Call {
		body := "Is calling you"
		if t.Language == "fr" {
			body = "Vous appelle"
		}
		return domain.PushMessage{Title: t.AuthorName, Body: body, URL: "/d/" + t.ChannelID, Tag: "channel-" + t.ChannelID, TTL: callTTL}
	}
	body := excerpt(t.Body)
	if t.MissedCall {
		body = "Missed call"
		if t.Language == "fr" {
			body = "Appel manqué"
		}
	}
	if t.Picture || t.File != "" {
		what, colon := "Picture", ": "
		if t.Language == "fr" {
			what, colon = "Image", " : "
		}
		if t.File != "" {
			what = t.File
		}
		if body != "" {
			what += colon + body
		}
		body = what
	}
	if t.CommunityID == "" {
		return domain.PushMessage{Title: t.AuthorName, Body: body, URL: "/d/" + t.ChannelID, Tag: "channel-" + t.ChannelID}
	}
	where := "#" + t.ChannelName + " · " + t.CommunityName
	title := t.AuthorName + " in " + where
	if t.Language == "fr" {
		title = t.AuthorName + " dans " + where
	}
	return domain.PushMessage{Title: title, Body: body, URL: "/c/" + t.CommunityID + "/" + t.ChannelID, Tag: "channel-" + t.ChannelID}
}

func excerpt(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= maxBody {
		return s
	}
	return string([]rune(s)[:maxBody-1]) + "…"
}
