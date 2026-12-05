package push

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

var ctx = context.Background()

const (
	key  = "BHfIbkedHn47s1CV319c69Z74GWJ-uuIGSAxJVysVVsf2hv4TlAxw9YDqGaPmOHyOgf7GFxR0ZuagoyIKJgAmL0"
	auth = "AAECAwQFBgcICQoLDA0ODw"
)

// fakeSubs keeps subscriptions in memory; targets are what PushTargets answers for each message.
type fakeSubs struct {
	mu      sync.Mutex
	subs    []domain.PushSubscription
	targets map[string][]domain.PushTarget
	gone    []string
	err     error
}

func (f *fakeSubs) ListPushSubscriptions(_ context.Context, user string, _ bool) ([]domain.PushSubscription, error) {
	var out []domain.PushSubscription
	for _, s := range f.subs {
		if s.UserID == user {
			out = append(out, s)
		}
	}
	return out, f.err
}

func (f *fakeSubs) SavePushSubscription(_ context.Context, s domain.PushSubscription, keep int) error {
	f.subs = append(slices.DeleteFunc(f.subs, func(o domain.PushSubscription) bool { return o.Endpoint == s.Endpoint }), s)
	if n := len(f.subs); n > keep {
		f.subs = f.subs[n-keep:]
	}
	return f.err
}

func (f *fakeSubs) DeletePushSubscription(_ context.Context, user, endpoint string) error {
	f.subs = slices.DeleteFunc(f.subs, func(o domain.PushSubscription) bool { return o.UserID == user && o.Endpoint == endpoint })
	return f.err
}

func (f *fakeSubs) DeletePushEndpoint(_ context.Context, endpoint string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gone = append(f.gone, endpoint)
	return nil
}

func (f *fakeSubs) PushTargets(_ context.Context, id string, _ bool) ([]domain.PushTarget, error) {
	if id == "broken" {
		return nil, errors.New("disk")
	}
	return f.targets[id], nil
}

type fakeSettings struct {
	values map[string]string
	err    error
}

func (f *fakeSettings) Setting(_ context.Context, k string) (string, error) {
	return f.values[k], f.err
}
func (f *fakeSettings) SetSetting(_ context.Context, k, v string) error {
	f.values[k] = v
	return nil
}

// fakeSender records what it sends; endpoints ending in "/gone" are gone, in "/fail" fail.
type fakeSender struct {
	mu    sync.Mutex
	sent  []string
	made  int
	block chan struct{} // when set, each send waits for it
}

func (f *fakeSender) NewVAPID() (domain.VAPID, error) {
	f.made++
	return domain.VAPID{PublicKey: "pub", PrivateKey: "priv"}, nil
}

func (f *fakeSender) Send(_ context.Context, _ domain.VAPID, _ string, s domain.PushSubscription, m domain.PushMessage) error {
	if f.block != nil {
		<-f.block
	}
	switch {
	case strings.HasSuffix(s.Endpoint, "/gone"):
		return domain.ErrPushGone
	case strings.HasSuffix(s.Endpoint, "/fail"):
		return errors.New("push service down")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, s.Endpoint+" "+m.Title+" | "+m.Body+" | "+m.URL+" | "+m.Tag)
	return nil
}

func (f *fakeSender) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := slices.Sorted(slices.Values(f.sent))
	f.sent = nil
	return out
}

func newService(watching func(string, string) bool) (*Service, *fakeSubs, *fakeSender, *fakeSettings) {
	subs, sender, settings := &fakeSubs{targets: map[string][]domain.PushTarget{}}, &fakeSender{}, &fakeSettings{values: map[string]string{}}
	if watching == nil {
		watching = func(string, string) bool { return false }
	}
	return NewService(Options{Subs: subs, Settings: settings, Sender: sender, AppURL: "https://chat.example",
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Watching: watching}), subs, sender, settings
}

// run runs s's workers until the test ends.
func run(t *testing.T, s *Service) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
}

// The VAPID keys are made once and kept; browsers subscribe with valid keys at known push services, named at most 100
// characters, and keep pushing while there are at most MaxDevices of them.
func TestDevices(t *testing.T) {
	s, subs, sender, settings := newService(nil)
	d, err := s.Devices(ctx, "ana")
	if err != nil || d.PublicKey != "pub" || d.Devices == nil || settings.values[vapidSetting] == "" {
		t.Fatalf("devices = %+v, %v", d, err)
	}
	again, _ := NewService(Options{Subs: subs, Settings: settings, Sender: sender, Log: slog.Default()}).Devices(ctx, "ana")
	if sender.made != 1 || again.PublicKey != "pub" {
		t.Errorf("keys made %d times", sender.made)
	}

	sub := func(endpoint, name string) Subscription {
		var in Subscription
		in.Name, in.Endpoint, in.Keys.P256dh, in.Keys.Auth = name, endpoint, key, auth
		return in
	}
	if err := s.Subscribe(ctx, "ana", "sess", sub("https://fcm.googleapis.com/a", "  "+strings.Repeat("é", 150))); err != nil {
		t.Fatal(err)
	}
	if got := subs.subs[0]; got.SessionID != "sess" || got.UserID != "ana" || got.Name != strings.Repeat("é", 100) {
		t.Errorf("saved %+v", got)
	}
	for name, in := range map[string]Subscription{
		"unknown service": sub("https://evil.example/a", "x"),
		"no keys":         {Endpoint: "https://fcm.googleapis.com/b"},
	} {
		if err := s.Subscribe(ctx, "ana", "sess", in); !errors.Is(err, domain.ErrPushEndpoint) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for i := range MaxDevices + 2 {
		_ = s.Subscribe(ctx, "ana", "sess", sub("https://fcm.googleapis.com/"+string(rune('c'+i)), "x"))
	}
	if d, _ := s.Devices(ctx, "ana"); len(d.Devices) != MaxDevices {
		t.Errorf("%d devices", len(d.Devices))
	}
	if err := s.Unsubscribe(ctx, "ana", subs.subs[0].Endpoint); err != nil || len(subs.subs) != MaxDevices-1 {
		t.Errorf("unsubscribe: %v, %d left", err, len(subs.subs))
	}

	settings.err = errors.New("disk")
	if _, err := NewService(Options{Subs: subs, Settings: settings, Sender: sender, Log: slog.Default()}).Devices(ctx, "ana"); err == nil {
		t.Error("devices without keys")
	}
}

func target(user, endpoint, language string) domain.PushTarget {
	return domain.PushTarget{Subscription: domain.PushSubscription{UserID: user, Endpoint: endpoint, Name: user}, Language: language,
		CommunityID: "club", CommunityName: "Club", ChannelID: "gen", ChannelName: "general", AuthorName: "Ana",
		Body: "hello\n  there " + strings.Repeat("x", 300)}
}

// A message's pushes go to its targets, in each one's language, but to the people watching its channel; a gone
// browser is forgotten, a failing one only logged.
func TestSend(t *testing.T) {
	s, subs, sender, _ := newService(func(user, channel string) bool { return user == "cy" && channel == "gen" })
	run(t, s)
	subs.targets["m1"] = []domain.PushTarget{target("bo", "bo/1", "fr"), target("bo", "bo/gone", "fr"), target("cy", "cy/1", "en"),
		target("dee", "dee/1", ""), target("dee", "dee/fail", "")}
	s.Message("m1")
	s.Message("none")
	s.Message("broken")
	s.Wait()
	body := "hello there " + strings.Repeat("x", 187) + "…"
	want := []string{
		"bo/1 Ana dans #general · Club | " + body + " | /c/club/gen | channel-gen",
		"dee/1 Ana in #general · Club | " + body + " | /c/club/gen | channel-gen",
	}
	if got := sender.got(); !slices.Equal(got, want) {
		t.Errorf("sent %q", got)
	}
	if !slices.Equal(subs.gone, []string{"bo/gone"}) {
		t.Errorf("gone = %v", subs.gone)
	}
	var nothing *Service
	nothing.Message("m1") // the API's tests run without pushes
}

// Past Queue messages waiting, a message's pushes are dropped and the send goes on; stopped, the workers push nothing
// more of what is queued.
func TestQueueFull(t *testing.T) {
	s, subs, sender, _ := newService(nil)
	sender.block = make(chan struct{})
	subs.targets["m"] = []domain.PushTarget{target("bo", "bo/1", "en")}
	for range Queue + 5 {
		s.Message("m")
	}
	if n := s.dropped.Load(); n != 5 {
		t.Errorf("dropped %d", n)
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	s.Run(ctx) // stopped: drains the queue
	s.Wait()
	close(sender.block)
	if got := sender.got(); len(got) != 0 {
		t.Errorf("sent after stopping: %v", got)
	}
}
