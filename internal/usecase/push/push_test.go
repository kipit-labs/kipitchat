package push

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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
	// later is what PushTargets answers once read again, when set: who is left midway.
	later map[string][]domain.PushTarget
	reads int
	gone  []string
	err   error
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

// CallTargets answers as PushTargets does for message "call <channel> <caller>".
func (f *fakeSubs) CallTargets(ctx context.Context, channel, caller string, ext bool) ([]domain.PushTarget, error) {
	return f.PushTargets(ctx, "call "+channel+" "+caller, ext)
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
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.reads++; f.reads > 1 && f.later != nil {
		return f.later[id], nil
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

// fakeSender records what it sends; endpoints ending in "/gone" are gone, in "/fail" fail, at a hang.test host hang
// until their time is out.
type fakeSender struct {
	mu    sync.Mutex
	sent  []string
	made  int
	block chan struct{} // when set, each send waits for it
	hung  atomic.Int32
}

func (f *fakeSender) NewVAPID() (domain.VAPID, error) {
	f.made++
	return domain.VAPID{PublicKey: "pub", PrivateKey: "priv"}, nil
}

func (f *fakeSender) Send(ctx context.Context, _ domain.VAPID, _ string, s domain.PushSubscription, m domain.PushMessage) error {
	if f.block != nil {
		<-f.block
	}
	switch {
	case strings.HasSuffix(host(s.Endpoint), "hang.test"):
		f.hung.Add(1)
		<-ctx.Done()
		return ctx.Err()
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

// A message with a picture says so, in the reader's language, before its text.
func TestPicturePush(t *testing.T) {
	for body, want := range map[string][2]string{"": {"Picture", "Image"}, "look\n here": {"Picture: look here", "Image : look here"}} {
		for i, lang := range []string{"en", "fr"} {
			tg := target("bo", "bo/1", lang)
			tg.Body, tg.Picture = body, true
			if got := notice(tg).Body; got != want[i] {
				t.Errorf("%s: %q, want %q", lang, got, want[i])
			}
		}
	}
}

// A message with a file says its name, before its text.
func TestFilePush(t *testing.T) {
	for body, want := range map[string][2]string{"": {"plan.pdf", "plan.pdf"}, "look": {"plan.pdf: look", "plan.pdf : look"}} {
		for i, lang := range []string{"en", "fr"} {
			tg := target("bo", "bo/1", lang)
			tg.Body, tg.File = body, "plan.pdf"
			if got := notice(tg).Body; got != want[i] {
				t.Errorf("%s: %q, want %q", lang, got, want[i])
			}
		}
	}
}

// A missed call says so in the reader's language, in place of the call's own notification.
func TestMissedCallPush(t *testing.T) {
	for lang, want := range map[string]string{"en": "Missed call", "fr": "Appel manqué"} {
		tg := domain.PushTarget{Language: lang, ChannelID: "dm", AuthorName: "Ana", MissedCall: true}
		calling := tg
		calling.Call, calling.MissedCall = true, false
		if got := notice(tg); got.Title != "Ana" || got.Body != want || got.Tag != notice(calling).Tag || got.TTL != 0 {
			t.Errorf("%s: %+v", lang, got)
		}
	}
}

// A call pushes who calls, in the other's language, unless they are looking at the conversation.
func TestCall(t *testing.T) {
	s, subs, sender, _ := newService(func(user, _ string) bool { return user == "cy" })
	run(t, s)
	for _, d := range []struct{ user, endpoint, lang string }{{"bo", "bo/1", "fr"}, {"bo", "bo/2", "en"}, {"cy", "cy/1", "en"}} {
		subs.targets["call dm ana"] = append(subs.targets["call dm ana"], domain.PushTarget{Subscription: domain.PushSubscription{UserID: d.user,
			Endpoint: d.endpoint}, Language: d.lang, ChannelID: "dm", AuthorName: "Ana", Call: true})
	}
	s.Call("dm", "ana")
	s.Wait()
	if got := sender.got(); !slices.Equal(got, []string{"bo/1 Ana | Vous appelle | /d/dm | channel-dm", "bo/2 Ana | Is calling you | /d/dm | channel-dm"}) {
		t.Errorf("sent %q", got)
	}
}

// Past Queue messages waiting, the oldest's pushes are dropped and the send goes on; stopped, the workers push nothing
// more of what is queued, and nothing more is queued.
func TestQueueFull(t *testing.T) {
	s, subs, sender, _ := newService(nil)
	sender.block = make(chan struct{})
	subs.targets["m"] = []domain.PushTarget{target("bo", "bo/1", "en")}
	for i := range Queue + 5 {
		s.Message(fmt.Sprint("m", i))
	}
	if n, first := s.dropped.Load(), <-s.queue; n != 5 || first.message != "m5" {
		t.Errorf("dropped %d, first left %+v", n, first)
	}
	s.pending.Done()
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	s.Run(ctx) // stopped: drains the queue
	s.Wait()
	s.Message("m")
	waited := make(chan struct{})
	go func() { s.Wait(); close(waited) }()
	select {
	case <-waited:
	case <-time.After(5 * time.Second):
		t.Fatal("a message queued after Run stopped is waited for")
	}
	close(sender.block)
	if got := sender.got(); len(got) != 0 {
		t.Errorf("sent after stopping: %v", got)
	}
}

func targets(n int, endpoint func(i int) string) []domain.PushTarget {
	out := make([]domain.PushTarget, n)
	for i := range out {
		out[i] = target(fmt.Sprint("u", i), endpoint(i), "en")
	}
	return out
}

// A push service that hangs is given up on after breakAfter sends, and skipped for the next messages; the others still
// get theirs.
func TestHangingPushService(t *testing.T) {
	s, subs, sender, _ := newService(nil)
	s.timeout = 20 * time.Millisecond
	run(t, s)
	subs.targets["m"] = append(targets(30, func(i int) string { return fmt.Sprint("https://hang.test/", i) }),
		targets(3, func(i int) string { return fmt.Sprint("https://fcm.googleapis.com/", i) })...)
	s.Message("m")
	s.Wait()
	if n := sender.hung.Load(); n < breakAfter || n > breakAfter+perMessage {
		t.Errorf("%d sends to the hanging service", n)
	}
	s.Message("m")
	s.Wait()
	if got := sender.got(); len(got) != 6 {
		t.Errorf("sent %d to the working service", len(got))
	}
	if n := sender.hung.Load(); n > breakAfter+perMessage {
		t.Errorf("hanging service tried again: %d", n)
	}
}

// A message's fan-out stops at its deadline, however many push services hang.
func TestMessageDeadline(t *testing.T) {
	s, subs, sender, _ := newService(nil)
	s.deadline = 50 * time.Millisecond
	run(t, s)
	subs.targets["m"] = targets(40, func(i int) string { return fmt.Sprint("https://", i, ".hang.test/") })
	start := time.Now()
	s.Message("m")
	s.Wait()
	if d, n := time.Since(start), sender.hung.Load(); d > 5*time.Second || n != perMessage {
		t.Errorf("%d sends in %v", n, d)
	}
	if len(s.hosts.hosts) != 0 {
		t.Errorf("the deadline counted against push services: %v", s.hosts.hosts)
	}
}

// Targets are read again every recheck browsers: someone kicked midway gets no more.
func TestRecheck(t *testing.T) {
	s, subs, sender, _ := newService(nil)
	run(t, s)
	all := targets(250, func(i int) string { return fmt.Sprint("https://fcm.googleapis.com/", i) })
	subs.targets["m"], subs.later = all, map[string][]domain.PushTarget{"m": all[:150]}
	s.Message("m")
	s.Wait()
	if got := sender.got(); len(got) != 150 || subs.reads != 2 {
		t.Errorf("sent %d, read targets %d times", len(got), subs.reads)
	}
}

// After breakFor, a push service is tried again; a success clears its failures.
func TestBreaker(t *testing.T) {
	var b breaker
	const e = "https://fcm.googleapis.com/x"
	for range breakAfter - 1 {
		b.record(e, true)
	}
	if !b.allow(e) || !b.record(e, true) || b.allow(e) || b.allow("https://fcm.googleapis.com/y") {
		t.Fatal("service not skipped after breakAfter failures")
	}
	if !b.allow("https://web.push.apple.com/x") {
		t.Error("another service skipped")
	}
	b.hosts["fcm.googleapis.com"].until = time.Now()
	if !b.allow(e) || !b.record(e, true) {
		t.Error("not skipped again after one more failure")
	}
	b.record(e, false)
	if !b.allow(e) || b.record(e, true) {
		t.Error("a success didn't clear the failures")
	}
	if host("::") != "" {
		t.Error("bad endpoint")
	}
}

// Push services may contact the app at its https address; Apple refuses an http one.
func TestSubject(t *testing.T) {
	if subject("https://chat.example") != "https://chat.example" || subject("http://localhost:8097") != "mailto:push@kipitchat.invalid" {
		t.Error("subject")
	}
}
