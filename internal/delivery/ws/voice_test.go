package ws

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
	"github.com/kipit-labs/kipitchat/internal/usecase/voice"
)

// sfu is an SFU that offers at once and counts the answers it got.
type sfu struct {
	mu      sync.Mutex
	peers   map[string]domain.PeerEvents
	answers int
}

func (f *sfu) Join(_, peer, _ string, ev domain.PeerEvents) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.peers[peer] = ev
	ev.Offer("offer")
	return nil
}

func (f *sfu) has(peer string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.peers[peer]
	return ok
}

func (f *sfu) Answer(peer, _ string) error {
	if !f.has(peer) {
		return domain.ErrNotFound
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers++
	return nil
}

func (f *sfu) Candidate(peer string, _ domain.ICECandidate) error {
	if !f.has(peer) {
		return domain.ErrNotFound
	}
	return nil
}

func (f *sfu) Mute(peer string, _, _ bool) error { return f.Candidate(peer, domain.ICECandidate{}) }

// Its screens are peers too: those opened by Share and Watch, till stopped.
func (f *sfu) Share(id string, ev domain.ScreenEvents) error {
	return f.Join("", id, "", domain.PeerEvents{Offer: ev.Offer})
}
func (f *sfu) Watch(id, _ string, ev domain.ScreenEvents) error       { return f.Share(id, ev) }
func (f *sfu) AnswerScreen(id, sdp string) error                      { return f.Answer(id, sdp) }
func (f *sfu) ScreenCandidate(id string, c domain.ICECandidate) error { return f.Candidate(id, c) }
func (f *sfu) StopScreen(id string)                                   { f.Leave(id) }

func (f *sfu) Leave(peer string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.peers, peer)
}

func (f *sfu) count() (peers, answers int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.peers), f.answers
}

// rooms has voice channel "v" in community "c", where alice and bob are members.
type rooms struct {
	domain.CommunityRepository
	domain.ChannelRepository
}

func (rooms) Channel(_ context.Context, me, id string) (domain.Channel, error) {
	if me != "alice" && me != "bob" {
		return domain.Channel{}, domain.ErrNotFound
	}
	if id == "v" {
		return domain.Channel{ID: "v", CommunityID: "c", Kind: domain.ChannelVoice}, nil
	}
	return domain.Channel{}, domain.ErrNotFound
}

func (rooms) Member(_ context.Context, community, user string) (domain.Member, error) {
	if community == "c" && (user == "alice" || user == "bob") {
		return domain.Member{UserID: user}, nil
	}
	return domain.Member{}, domain.ErrNotFound
}

// voiceHub is testHub with voice on: its events go to community c's members.
func voiceHub(t *testing.T) (*voice.Service, *sfu, *httptest.Server) {
	t.Helper()
	f := &sfu{peers: map[string]domain.PeerEvents{}}
	var h *Hub
	v := voice.NewService(f, rooms{}, communities.NewService(rooms{}), nil, 1, voice.Events{
		State: func(p domain.Participant) { h.Publish(context.Background(), p.CommunityID, VoiceState, p, "") },
		Left: func(c, ch, u string) {
			h.Publish(context.Background(), c, VoiceLeft, map[string]string{"channel_id": ch, "user_id": u}, "")
		},
	})
	h, srv := testHub(t, Options{Voice: v})
	return v, f, srv
}

type vframe struct {
	T string
	D map[string]any
}

// nextv is c's next frame, its data of any type.
func nextv(t *testing.T, c *websocket.Conn) vframe {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, b, err := c.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var f vframe
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("frame %s: %v", b, err)
	}
	return f
}

func TestVoiceFrames(t *testing.T) {
	v, f, srv := voiceHub(t)
	alice, bob := dial(t, srv, "alice"), dial(t, srv, "bob")
	send(t, alice, `{"t":"voice.join","d":{"channel_id":"v"}}`)
	if f := nextv(t, alice); f.T != VoiceOffer || f.D["sdp"] != "offer" {
		t.Fatalf("offer: %+v", f)
	}
	for _, c := range []*websocket.Conn{alice, bob} {
		if f := nextv(t, c); f.T != VoiceState || f.D["user_id"] != "alice" || f.D["name"] != "ALICE" || f.D["muted"] != false {
			t.Errorf("state: %+v", f)
		}
	}
	// An answer may be over 4 KiB; nothing else may.
	send(t, alice, `{"t":"voice.answer","d":{"sdp":"`+strings.Repeat("a", 20_000)+`"}}`)
	send(t, alice, `{"t":"voice.candidate","d":{"candidate":"c"}}`)
	// bob has no call: his frames reach no one's.
	for _, frame := range []string{`{"t":"voice.answer","d":{"sdp":"x"}}`, `{"t":"voice.candidate","d":{}}`,
		`{"t":"voice.mute","d":{"muted":true}}`} {
		send(t, bob, frame)
		if f := nextv(t, bob); f.T != Error || f.D["code"] != "not_found" {
			t.Errorf("%s from bob: %+v", frame, f)
		}
	}
	// A join refused ends the call it would have been.
	send(t, bob, `{"t":"voice.join","d":{"channel_id":"nope"}}`)
	if f := nextv(t, bob); f.T != VoiceEnd || f.D["code"] != "not_found" {
		t.Errorf("joining nothing: %+v", f)
	}
	for _, frame := range []string{`{"t":"voice.join","d":{"channel_id":"` +
		strings.Repeat("x", 65) + `"}}`, `{"t":"voice.answer","d":"x"}`, `{"t":"voice.dance","d":{}}`} {
		send(t, bob, frame)
		if f := nextv(t, bob); f.T != Error || (f.D["code"] != "not_found" && f.D["code"] != "invalid_frame") {
			t.Errorf("%s: %+v", frame, f)
		}
	}
	eventually(t, "alice's answer", func() bool { _, a := f.count(); return a == 1 })
	send(t, alice, `{"t":"voice.mute","d":{"muted":true}}`)
	if f := nextv(t, bob); f.T != VoiceState || f.D["muted"] != true {
		t.Errorf("mute: %+v", f)
	}

	// Kicked from the community: the call ends, and the socket hears why.
	_ = nextv(t, alice) // her own state
	v.DropMember("c", "alice")
	if f := nextv(t, alice); f.T != VoiceLeft {
		t.Errorf("left: %+v", f)
	}
	if f := nextv(t, alice); f.T != VoiceEnd || f.D["code"] != "not_found" {
		t.Errorf("end: %+v", f)
	}

	// A call ends with its socket.
	send(t, bob, `{"t":"voice.join","d":{"channel_id":"v"}}`)
	eventually(t, "bob's call", func() bool { return v.Calls() == 1 })
	_ = bob.CloseNow()
	eventually(t, "bob's call ends", func() bool { return v.Calls() == 0 })
	if peers, _ := f.count(); peers != 0 {
		t.Errorf("%d peers", peers)
	}
}

// A move refused ends the call it was moving from too: the client let go of it on voice.end, so its person isn't left
// in a channel they no longer hear.
func TestVoiceMoveRefused(t *testing.T) {
	v, _, srv := voiceHub(t)
	alice := dial(t, srv, "alice")
	send(t, alice, `{"t":"voice.join","d":{"channel_id":"v"}}`)
	_ = nextv(t, alice) // the offer
	_ = nextv(t, alice) // her state
	send(t, alice, `{"t":"voice.join","d":{"channel_id":"nope"}}`)
	if f := nextv(t, alice); f.T != VoiceLeft {
		t.Errorf("left: %+v", f)
	}
	if f := nextv(t, alice); f.T != VoiceEnd || f.D["code"] != "not_found" {
		t.Errorf("end: %+v", f)
	}
	if n := v.Calls(); n != 0 {
		t.Errorf("%d calls", n)
	}
}

func TestVoiceLimits(t *testing.T) {
	v, f, srv := voiceHub(t)
	alice := dial(t, srv, "alice")
	big := dial(t, srv, "bob")
	send(t, big, `{"t":"typing","d":{"channel_id":"`+strings.Repeat("x", 5000)+`"}}`)
	if code := closed(t, big); code != websocket.StatusMessageTooBig {
		t.Errorf("a big typing frame closed with %v", code)
	}
	send(t, alice, `{"t":"voice.join","d":{"channel_id":"v"}}`)
	_ = nextv(t, alice) // the offer
	_ = nextv(t, alice) // her state
	for range voicePerSecond + 20 {
		send(t, alice, `{"t":"voice.answer","d":{"sdp":"x"}}`)
	}
	send(t, alice, `{"t":"voice.leave","d":{}}`)
	eventually(t, "the frames read", func() bool { return v.Calls() == 0 })
	if _, answers := f.count(); answers == 0 || answers > voicePerSecond {
		t.Errorf("%d answers in a second", answers)
	}
}

func TestVoiceOff(t *testing.T) {
	_, srv := testHub(t, Options{})
	c := dial(t, srv, "alice")
	send(t, c, `{"t":"voice.join","d":{"channel_id":"v"}}`)
	if f := nextv(t, c); f.T != Error || f.D["code"] != "invalid_frame" {
		t.Errorf("voice off: %+v", f)
	}
}

// Sharing and watching: each side's frames reach only the socket's own screens, and one refused ends the screen it would
// have been.
func TestScreenFrames(t *testing.T) {
	_, f, srv := voiceHub(t)
	alice, bob := dial(t, srv, "alice"), dial(t, srv, "bob")
	next := func(c *websocket.Conn, typ string) map[string]any {
		t.Helper()
		for {
			if f := nextv(t, c); f.T == typ {
				return f.D
			}
		}
	}
	send(t, bob, `{"t":"screen.watch","d":{"user_id":"alice"}}`)
	if d := next(bob, ScreenEnd); d["side"] != "watch" || d["code"] != "not_found" {
		t.Errorf("watching out of a call: %v", d)
	}
	send(t, alice, `{"t":"voice.join","d":{"channel_id":"v"}}`)
	send(t, bob, `{"t":"voice.join","d":{"channel_id":"v"}}`)
	send(t, alice, `{"t":"screen.share","d":{}}`)
	if d := next(alice, ScreenOffer); d["side"] != "share" || d["sdp"] != "offer" {
		t.Errorf("offer to the sharer: %v", d)
	}
	for d := next(bob, VoiceState); d["sharing"] != true; d = next(bob, VoiceState) {
	}
	send(t, bob, `{"t":"screen.share","d":{}}`)
	if d := next(bob, ScreenEnd); d["side"] != "share" || d["code"] != "screens_full" {
		t.Errorf("a second screen: %v", d)
	}
	send(t, bob, `{"t":"screen.watch","d":{"user_id":"alice"}}`)
	if d := next(bob, ScreenOffer); d["side"] != "watch" {
		t.Errorf("offer to the watcher: %v", d)
	}
	send(t, bob, `{"t":"screen.answer","d":{"side":"watch","sdp":"`+strings.Repeat("a", 5000)+`"}}`)
	send(t, bob, `{"t":"screen.candidate","d":{"side":"watch","candidate":"c"}}`)
	eventually(t, "bob's answer", func() bool { _, a := f.count(); return a == 1 })
	for frame, code := range map[string]string{
		`{"t":"screen.answer","d":{"side":"share","sdp":"x"}}`: "not_found", // he shares none
		`{"t":"screen.answer","d":{"side":"alice","sdp":"x"}}`: "invalid_frame",
		`{"t":"screen.dance","d":{"side":"watch"}}`:            "invalid_frame",
		`{"t":"screen.answer","d":"x"}`:                        "invalid_frame",
	} {
		send(t, bob, frame)
		if d := next(bob, Error); d["code"] != code {
			t.Errorf("%s: %v", frame, d)
		}
	}
	send(t, alice, `{"t":"screen.stop","d":{"side":"share"}}`)
	if d := next(bob, ScreenEnd); d["side"] != "watch" || d["code"] != "" {
		t.Errorf("the screen stopped: %v", d)
	}
}
