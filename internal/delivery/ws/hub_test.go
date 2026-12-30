package ws

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// testHub serves h at a test server where ?user= says who signs in; their session token is "tok-<user>". Community
// "c" holds alice and bob; channel "general" is c's, alice and bob may type there.
func testHub(t testing.TB, o Options) (*Hub, *httptest.Server) {
	t.Helper()
	if o.Authenticate == nil {
		o.Authenticate = func(_ context.Context, token string) (string, string, string, error) {
			return strings.ToUpper(strings.TrimPrefix(token, "tok-")), "", "", nil
		}
	}
	o.Audience = func(_ context.Context, community string) ([]string, error) {
		if community == "c" || community == "general" {
			return []string{"alice", "bob"}, nil
		}
		return nil, errors.New("no such community")
	}
	o.Typing = func(_ context.Context, me, channel string) (domain.Channel, error) {
		if channel == "general" && (me == "alice" || me == "bob") {
			return domain.Channel{ID: channel, CommunityID: "c"}, nil
		}
		return domain.Channel{}, domain.ErrNotFound
	}
	o.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	h := New(o)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := r.URL.Query().Get("user")
		if err := h.Serve(w, r, user, "tok-"+user); err != nil {
			http.Error(w, err.Error(), http.StatusTooManyRequests)
		}
	}))
	t.Cleanup(srv.Close)
	return h, srv
}

// open dials user's socket with opts, and returns the upgrade's status.
func open(t *testing.T, srv *httptest.Server, user string, opts *websocket.DialOptions) (*websocket.Conn, int, error) {
	c, res, err := websocket.Dial(t.Context(), "ws"+strings.TrimPrefix(srv.URL, "http")+"?user="+user, opts)
	if res == nil {
		return c, 0, err
	}
	if res.Body != nil { // nil once upgraded
		_ = res.Body.Close()
	}
	return c, res.StatusCode, err
}

// dial opens user's socket and reads its hello.
func dial(t *testing.T, srv *httptest.Server, user string) *websocket.Conn {
	t.Helper()
	c, _, err := open(t, srv, user, nil)
	if err != nil {
		t.Fatalf("dial %s: %v", user, err)
	}
	t.Cleanup(func() { _ = c.CloseNow() })
	if f := next(t, c); f.T != Hello {
		t.Fatalf("%s's first frame: %+v", user, f)
	}
	return c
}

type frame struct {
	T string
	D map[string]string
}

// next is c's next frame.
func next(t *testing.T, c *websocket.Conn) frame {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, b, err := c.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var f frame
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("frame %s: %v", b, err)
	}
	return f
}

// closed is the status c was closed with, once it is.
func closed(t *testing.T, c *websocket.Conn) websocket.StatusCode {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for {
		if _, _, err := c.Read(ctx); err != nil {
			if ctx.Err() != nil {
				t.Fatal("still open")
			}
			return websocket.CloseStatus(err)
		}
	}
}

// eventually waits until ok holds, failing after 5 seconds.
func eventually(t testing.TB, what string, ok func() bool) {
	t.Helper()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	deadline := time.After(5 * time.Second)
	for !ok() {
		select {
		case <-tick.C:
		case <-deadline:
			t.Fatalf("never: %s", what)
		}
	}
}

func send(t *testing.T, c *websocket.Conn, s string) {
	t.Helper()
	if err := c.Write(t.Context(), websocket.MessageText, []byte(s)); err != nil {
		t.Fatal(err)
	}
}

// A community's events reach its members' sockets, every tab of theirs, and no one else's.
func TestPublish(t *testing.T) {
	h, srv := testHub(t, Options{})
	alice, alice2, bob, eve := dial(t, srv, "alice"), dial(t, srv, "alice"), dial(t, srv, "bob"), dial(t, srv, "eve")
	h.Publish(t.Context(), "c", MessageNew, map[string]string{"body": "hi"}, "bob")
	for _, c := range []*websocket.Conn{alice, alice2} {
		if f := next(t, c); f.T != MessageNew || f.D["body"] != "hi" {
			t.Errorf("alice got %+v", f)
		}
	}
	h.Publish(t.Context(), "nope", MessageNew, nil, "") // logged, sent to no one
	h.ToUser("eve", MemberRemove, map[string]string{"user_id": "eve"})
	h.ToUser("bob", MemberRemove, map[string]string{"user_id": "bob"})
	if f := next(t, eve); f.T != MemberRemove || f.D["user_id"] != "eve" {
		t.Errorf("eve, outside c, got %+v first", f)
	}
	if f := next(t, bob); f.T != MemberRemove {
		t.Errorf("bob, left out, got %+v first", f)
	}
	if h.Count() != 4 {
		t.Errorf("%d sockets", h.Count())
	}
}

// Typing goes to the channel's people but the typist, when they may write there; anything else is answered with
// an error frame.
func TestTyping(t *testing.T) {
	_, srv := testHub(t, Options{})
	alice, bob, eve := dial(t, srv, "alice"), dial(t, srv, "bob"), dial(t, srv, "eve")
	send(t, alice, `{"t":"typing","d":{"channel_id":"general"}}`)
	if f := next(t, bob); f.T != Typing || f.D["user_id"] != "alice" || f.D["name"] != "ALICE" || f.D["channel_id"] != "general" ||
		f.D["community_id"] != "c" {
		t.Errorf("bob got %+v", f)
	}
	send(t, eve, `{"t":"typing","d":{"channel_id":"general"}}`)
	for _, c := range []string{`{"t":"voice.join"}`, `not json`, `{"t":"typing","d":"general"}`} {
		send(t, alice, c)
	}
	if f := next(t, eve); f.T != Error || f.D["code"] != "not_found" {
		t.Errorf("eve typing outside: %+v", f)
	}
	for range 3 {
		if f := next(t, alice); f.T != Error || f.D["code"] != "invalid_frame" {
			t.Errorf("a frame the server doesn't take: %+v", f)
		}
	}
	if err := alice.Write(t.Context(), websocket.MessageBinary, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if f := next(t, alice); f.D["code"] != "invalid_frame" {
		t.Errorf("binary: %+v", f)
	}
}

// Typing is told under the typist's name of the moment, and only while their session lasts.
func TestTypingSession(t *testing.T) {
	var names sync.Map // token → name; none: signed out
	names.Store("tok-alice", "Alice")
	names.Store("tok-bob", "Bob")
	h, srv := testHub(t, Options{Authenticate: func(_ context.Context, token string) (string, string, string, error) {
		if n, ok := names.Load(token); ok {
			return n.(string), "", "", nil
		}
		return "", "", "", domain.ErrUnauthorized
	}})
	alice, bob := dial(t, srv, "alice"), dial(t, srv, "bob")
	names.Store("tok-alice", "Alicia")
	send(t, alice, `{"t":"typing","d":{"channel_id":"general"}}`)
	if f := next(t, bob); f.T != Typing || f.D["name"] != "Alicia" {
		t.Errorf("renamed: %+v", f)
	}
	names.Delete("tok-bob")
	send(t, bob, `{"t":"typing","d":{"channel_id":"general"}}`)
	if code := closed(t, bob); code != StatusSignedOut {
		t.Errorf("typing signed out: %v", code)
	}
	h.ToUser("alice", MessageNew, nil)
	if f := next(t, alice); f.T != MessageNew { // nothing of bob's typing came first
		t.Errorf("alice got %+v", f)
	}
}

// A user holds PerUser sockets at most; another site's page can't open one; a frame over ReadLimit closes it.
func TestLimits(t *testing.T) {
	h, srv := testHub(t, Options{PerUser: 2, ReadLimit: 64})
	dial(t, srv, "alice")
	big := dial(t, srv, "alice")
	if _, status, err := open(t, srv, "alice", nil); err == nil || status != http.StatusTooManyRequests {
		t.Errorf("third socket: %d %v", status, err)
	}
	dial(t, srv, "bob")
	evil := &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"https://evil.example"}}}
	if _, status, err := open(t, srv, "bob", evil); err == nil || status != http.StatusForbidden {
		t.Errorf("from another origin: %d %v", status, err)
	}
	send(t, big, `{"t":"typing","d":{"channel_id":"`+strings.Repeat("x", 64)+`"}}`)
	if code := closed(t, big); code != websocket.StatusMessageTooBig {
		t.Errorf("big frame closed with %v", code)
	}
	eventually(t, "the big frame's socket goes", func() bool { return h.Count() == 2 })
}

// A client that stops answering pings is dropped; one whose session ended is closed as signed out, by the heartbeat
// or at once by Recheck.
func TestHeartbeatAndSessions(t *testing.T) {
	var signedOut atomic.Value
	signedOut.Store("")
	auth := func(_ context.Context, token string) (string, string, string, error) {
		if token == signedOut.Load() {
			return "", "", "", domain.ErrUnauthorized
		}
		return strings.TrimPrefix(token, "tok-"), "", "", nil
	}
	h, srv := testHub(t, Options{Authenticate: auth, Heartbeat: 20 * time.Millisecond})
	dial(t, srv, "mute") // reads nothing, so answers no ping
	eventually(t, "the silent socket is dropped", func() bool { return h.Count() == 0 })

	alice, bob := dial(t, srv, "alice"), dial(t, srv, "bob")
	signedOut.Store("tok-bob")
	if code := closed(t, bob); code != StatusSignedOut {
		t.Errorf("bob closed with %v", code)
	}
	h2, srv2 := testHub(t, Options{Authenticate: auth})
	carol, dave := dial(t, srv2, "carol"), dial(t, srv2, "dave")
	checked := 0
	signedOut.Store("tok-carol")
	h2.o.Authenticate = func(ctx context.Context, token string) (string, string, string, error) {
		checked++
		return auth(ctx, token)
	}
	h2.Recheck(t.Context(), []string{"carol"})
	if code := closed(t, carol); code != StatusSignedOut {
		t.Errorf("carol closed with %v", code)
	}
	if checked != 1 { // dave's socket isn't checked
		t.Errorf("%d sockets checked", checked)
	}
	h2.ToUser("dave", MessageNew, nil)
	if f := next(t, dave); f.T != MessageNew {
		t.Errorf("dave got %+v", f)
	}
	h.Publish(t.Context(), "c", MessageNew, nil, "")
	if f := next(t, alice); f.T != MessageNew {
		t.Errorf("alice got %+v", f)
	}
}

// A client too slow to read its events is dropped: the hub never waits for it.
func TestSlowClientDropped(t *testing.T) {
	h, srv := testHub(t, Options{Buffer: 2})
	dial(t, srv, "alice") // reads nothing more
	big := strings.Repeat("x", 64<<10)
	for i := 0; h.Count() > 0; i++ {
		if i == 10_000 {
			t.Fatal("never dropped")
		}
		h.Publish(t.Context(), "c", MessageNew, big, "")
	}
}

// An event whose audience was read before someone's removal reaches them before their member.remove, never after.
func TestRemovalOrder(t *testing.T) {
	h, srv := testHub(t, Options{})
	bob := dial(t, srv, "bob")
	reading, release := make(chan struct{}), make(chan struct{})
	h.o.Audience = func(context.Context, string) ([]string, error) {
		close(reading)
		<-release
		return []string{"bob"}, nil
	}
	go h.Publish(t.Context(), "c", MessageNew, nil, "")
	<-reading
	removed := make(chan struct{})
	go func() {
		h.ToUser("bob", MemberRemove, nil)
		close(removed)
	}()
	for range 1000 { // let the removal run: it waits for the event (unordered, it would go first)
		runtime.Gosched()
	}
	close(release)
	<-removed
	if a, b := next(t, bob), next(t, bob); a.T != MessageNew || b.T != MemberRemove {
		t.Errorf("bob got %s then %s", a.T, b.T)
	}
}

// PublishTo reaches those named who are in the room still, and no one else.
func TestPublishTo(t *testing.T) {
	h, srv := testHub(t, Options{})
	alice, bob, eve := dial(t, srv, "alice"), dial(t, srv, "bob"), dial(t, srv, "eve")
	h.o.Audience = func(context.Context, string) ([]string, error) { return []string{"alice", "bob"}, nil }
	h.PublishTo(t.Context(), "c", Mention, nil, []string{"bob", "eve"})
	h.PublishTo(t.Context(), "c", Mention, nil, nil)
	for _, u := range []string{"alice", "bob", "eve"} {
		h.ToUser(u, Channels, nil)
	}
	if f := next(t, bob); f.T != Mention {
		t.Errorf("bob got %s", f.T)
	}
	for who, c := range map[string]*websocket.Conn{"alice": alice, "bob": bob, "eve": eve} {
		if f := next(t, c); f.T != Channels {
			t.Errorf("%s got %s", who, f.T)
		}
	}
}

// A tab says which channel it shows (focus): its person is watching it, until the tab shows another, none, or closes.
// A frame naming an id too long is refused; past focusPerSecond in a second, frames are dropped.
func TestFocus(t *testing.T) {
	h, srv := testHub(t, Options{})
	alice := dial(t, srv, "alice")
	write := func(f string) {
		t.Helper()
		if err := alice.Write(t.Context(), websocket.MessageText, []byte(f)); err != nil {
			t.Fatal(err)
		}
	}
	// settled sends a frame the hub refuses and reads the refusal: the frames before it are handled.
	settled := func() {
		t.Helper()
		write(`{"t":"nope"}`)
		if f := next(t, alice); f.T != Error || f.D["code"] != "invalid_frame" {
			t.Fatalf("got %+v", f)
		}
	}
	if h.Watching("alice", "general") {
		t.Fatal("watching before any focus")
	}
	write(`{"t":"focus","d":{"channel_id":"general"}}`)
	settled()
	if !h.Watching("alice", "general") || h.Watching("alice", "random") || h.Watching("bob", "general") {
		t.Error("focus on general")
	}
	write(`{"t":"focus","d":{"channel_id":"` + strings.Repeat("x", 65) + `"}}`)
	if f := next(t, alice); f.T != Error || f.D["code"] != "invalid_frame" {
		t.Errorf("a long id: %+v", f)
	}
	write(`{"t":"focus","d":{"channel_id":""}}`)
	settled()
	if h.Watching("alice", "general") {
		t.Error("still watching after focus on none")
	}
	write(`{"t":"focus","d":{"channel_id":"general"}}`)
	settled()
	for i := range 2 * focusPerSecond {
		write(fmt.Sprintf(`{"t":"focus","d":{"channel_id":"c%d"}}`, i))
	}
	settled()
	if h.Watching("alice", fmt.Sprint("c", 2*focusPerSecond-1)) {
		t.Error("a flood of focus frames all taken")
	}
	_ = alice.Close(websocket.StatusNormalClosure, "")
	for start := time.Now(); h.Watching("alice", "general"); {
		if time.Since(start) > 5*time.Second {
			t.Fatal("watching after the tab closed")
		}
		runtime.Gosched()
	}
}
