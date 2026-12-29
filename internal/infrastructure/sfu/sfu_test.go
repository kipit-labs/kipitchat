package sfu

import (
	"errors"
	"net"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sfu/sfutest"
)

func newSFU(t *testing.T, c Config) *SFU {
	t.Helper()
	c.PublicIP = "127.0.0.1"
	s, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// member is a client in a room, signalled straight to the SFU, and what the SFU told of it.
type member struct {
	*sfutest.Client
	id      string
	mu      sync.Mutex
	talking []bool
	offers  []string
	ended   chan error
	once    sync.Once
	// hangUp closes the client and stops answering for it.
	hangUp func()
}

func (m *member) talks() []bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]bool(nil), m.talking...)
}

// join opens a peer for user in room with a client on networks; answer false leaves its offers unanswered.
func join(t *testing.T, s *SFU, room, user string, answer bool, networks ...webrtc.NetworkType) *member {
	t.Helper()
	c, err := sfutest.New(networks...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	m := &member{Client: c, id: user + "-peer", ended: make(chan error, 1)}
	offers, done := make(chan string, 16), make(chan struct{})
	go func() {
		for {
			var sdp string
			select {
			case <-done:
				return
			case sdp = <-offers:
			}
			a, err := c.Answer(sdp)
			if err == nil {
				err = s.Answer(m.id, a)
			}
			if err != nil {
				t.Logf("answer: %v", err) // the client or its peer closed meanwhile: the tests check what was heard
			}
		}
	}()
	m.hangUp = func() { m.once.Do(func() { close(done); _ = c.Close() }) }
	t.Cleanup(m.hangUp)
	err = s.Join(room, m.id, user, domain.PeerEvents{
		Offer: func(sdp string) {
			m.mu.Lock()
			m.offers = append(m.offers, sdp)
			m.mu.Unlock()
			if answer {
				select {
				case offers <- sdp:
				case <-done:
				}
			}
		},
		Talking: func(on bool) {
			m.mu.Lock()
			m.talking = append(m.talking, on)
			m.mu.Unlock()
		},
		Ended: func(err error) { m.ended <- err },
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// waitFor fails unless cond holds within 10 s.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		<-tick.C
	}
}

// heardMore waits until m heard n more packets from user than now.
func heardMore(t *testing.T, m *member, user string, n int) {
	t.Helper()
	from := m.HeardFrom(user)
	waitFor(t, "packets from "+user, func() bool { return m.HeardFrom(user) >= from+n })
}

func TestForwardsAudioAndTalking(t *testing.T) {
	s := newSFU(t, Config{})
	ana := join(t, s, "room", "ana", true)
	bo := join(t, s, "room", "bo", true)
	ana.Talk(true)
	bo.Talk(false)
	heardMore(t, bo, "ana", 10)
	heardMore(t, ana, "bo", 10)
	waitFor(t, "ana talking", func() bool { tk := ana.talks(); return len(tk) > 0 && tk[0] })
	if tk := bo.talks(); len(tk) != 0 {
		t.Errorf("bo, quiet, talked: %v", tk)
	}
	// One audio m-line each way per person, and no video anywhere.
	ana.mu.Lock()
	first := ana.offers[0]
	ana.mu.Unlock()
	if strings.Count(first, "m=audio") != 1 || strings.Contains(first, "m=video") {
		t.Errorf("first offer:\n%s", first)
	}
	if !strings.Contains(first, "127.0.0.1") {
		t.Errorf("the public IP isn't a candidate:\n%s", first)
	}
}

func TestMuteAndDeafen(t *testing.T) {
	s := newSFU(t, Config{})
	ana, bo, cy := join(t, s, "room", "ana", true), join(t, s, "room", "bo", true), join(t, s, "room", "cy", true)
	for _, m := range []*member{ana, bo, cy} {
		m.Talk(true)
	}
	heardMore(t, bo, "ana", 5)
	heardMore(t, cy, "bo", 5)

	if err := s.Mute(ana.id, true, false); err != nil {
		t.Fatal(err)
	}
	heardMore(t, bo, "cy", 5) // what was on its way when muted
	before := bo.HeardFrom("ana")
	heardMore(t, bo, "cy", 25)
	if got := bo.HeardFrom("ana"); got != before {
		t.Errorf("bo heard %d packets from ana muted", got-before)
	}
	waitFor(t, "ana quiet", func() bool { tk := ana.talks(); return len(tk) > 0 && !tk[len(tk)-1] })

	if err := s.Mute(bo.id, false, true); err != nil {
		t.Fatal(err)
	}
	heardMore(t, ana, "cy", 5)
	before = bo.HeardFrom("cy")
	heardMore(t, ana, "cy", 25)
	if got := bo.HeardFrom("cy"); got != before {
		t.Errorf("bo heard %d packets deafened", got-before)
	}
	if err := s.Mute("nobody", true, true); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("mute nobody: %v", err)
	}
}

func TestLeaveStopsBothWays(t *testing.T) {
	s := newSFU(t, Config{})
	ana, bo := join(t, s, "room", "ana", true), join(t, s, "room", "bo", true)
	other := join(t, s, "other", "cy", true) // another room hears neither
	ana.Talk(true)
	bo.Talk(true)
	other.Talk(true)
	heardMore(t, bo, "ana", 5)
	heardMore(t, ana, "bo", 5)
	s.Leave(ana.id)
	s.Leave(ana.id) // twice is nothing
	waitFor(t, "ana closed", func() bool { return ana.PC.ConnectionState() != webrtc.PeerConnectionStateConnected })
	before := bo.HeardFrom("ana")
	if s.Peers() != 2 {
		t.Errorf("%d peers", s.Peers())
	}
	if err := s.Answer(ana.id, "v=0"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("answer for a peer gone: %v", err)
	}
	if bo.HeardFrom("cy") != 0 || other.HeardFrom("bo") != 0 {
		t.Error("rooms heard each other")
	}
	if got := bo.HeardFrom("ana"); got-before > 5 {
		t.Errorf("bo heard %d packets from ana after she left", got-before)
	}
}

func TestTCP(t *testing.T) {
	s := newSFU(t, Config{})
	ana := join(t, s, "room", "ana", true, webrtc.NetworkTypeTCP4)
	bo := join(t, s, "room", "bo", true, webrtc.NetworkTypeTCP4)
	ana.Talk(true)
	heardMore(t, bo, "ana", 10)
}

func TestEnds(t *testing.T) {
	s := newSFU(t, Config{ConnectTimeout: 300 * time.Millisecond, NoMedia: 600 * time.Millisecond})
	silent := join(t, s, "room", "ana", false) // never answers: ICE never starts
	if err := <-silent.ended; !errors.Is(err, domain.ErrICEFailed) {
		t.Errorf("unanswered: %v", err)
	}
	mute := join(t, s, "room", "bo", true) // connects, sends nothing
	if err := <-mute.ended; !errors.Is(err, domain.ErrNoMedia) {
		t.Errorf("no media: %v", err)
	}
	stops := join(t, s, "room", "cy", true) // sends, then stops
	waitFor(t, "cy connected", func() bool { return stops.PC.ConnectionState() == webrtc.PeerConnectionStateConnected })
	for range 5 {
		if err := stops.Send(true); err != nil {
			t.Fatal(err)
		}
	}
	if err := <-stops.ended; !errors.Is(err, domain.ErrNoMedia) {
		t.Errorf("stopped sending: %v", err)
	}
	if s.Peers() != 0 {
		t.Errorf("%d peers", s.Peers())
	}
}

func TestCandidates(t *testing.T) {
	s := newSFU(t, Config{})
	ana := join(t, s, "room", "ana", true)
	idx := uint16(0)
	for range maxCandidates + 10 {
		if err := s.Candidate(ana.id, domain.ICECandidate{Candidate: "candidate:1 1 udp 1 nowhere.local 9 typ host", SDPMLineIndex: &idx}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Candidate("nobody", domain.ICECandidate{}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("candidate for nobody: %v", err)
	}
	// Still a call: bo hears ana.
	bo := join(t, s, "room", "bo", true)
	ana.Talk(true)
	heardMore(t, bo, "ana", 5)
}

func TestNoLeaks(t *testing.T) {
	s := newSFU(t, Config{})
	stay := join(t, s, "room", "stay", true)
	stay.Talk(true)
	heardFrom := join(t, s, "room", "bo", true) // stay connected, its goroutines all running
	heardMore(t, heardFrom, "stay", 2)
	s.Leave(heardFrom.id)
	heardFrom.hangUp()
	waitFor(t, "one peer", func() bool { return s.Peers() == 1 })
	base := settled(t)
	for range 20 {
		m := join(t, s, "room", "ana", true)
		m.Talk(true)
		heardMore(t, m, "stay", 2)
		s.Leave(m.id)
		m.hangUp()
	}
	for range 5 {
		shares := screenOf(t, s, "shared", "")
		shares.Play(1000)
		watches := screenOf(t, s, "watched", "shared")
		seesMore(t, watches, 5)
		s.StopScreen("shared")
		_, _ = shares.Close(), watches.Close()
	}
	defer func() {
		if t.Failed() {
			b := make([]byte, 4<<20)
			t.Logf("%d > %d\n%s", runtime.NumGoroutine(), base, b[:runtime.Stack(b, true)])
		}
	}()
	waitFor(t, "goroutines back", func() bool { return runtime.NumGoroutine() <= base+2 })
	if s.Peers() != 1 {
		t.Errorf("%d peers", s.Peers())
	}
	// The one who stayed was offered again each time, and its transceivers are reused: the offer doesn't grow.
	stay.mu.Lock()
	last := stay.offers[len(stay.offers)-1]
	stay.mu.Unlock()
	if n := strings.Count(last, "m=audio"); n > 2 {
		t.Errorf("%d audio m-lines after 20 joins and leaves", n)
	}
}

// settled is the number of goroutines once it stayed the same for 200 ms: those of peers just closed are gone.
func settled(t *testing.T) int {
	t.Helper()
	last, since := -1, time.Now()
	waitFor(t, "goroutines settled", func() bool {
		if n := runtime.NumGoroutine(); n != last {
			last, since = n, time.Now()
		}
		return time.Since(since) >= 200*time.Millisecond
	})
	return last
}

func TestNew(t *testing.T) {
	// A voice port taken, UDP or TCP, is an error, not an SFU deaf on one of them.
	u, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	if _, err := New(Config{Port: u.LocalAddr().(*net.UDPAddr).Port}); err == nil || !strings.Contains(err.Error(), "UDP") {
		t.Errorf("UDP taken: %v", err)
	}
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if _, err := New(Config{Port: l.Addr().(*net.TCPAddr).Port}); err == nil || !strings.Contains(err.Error(), "TCP") {
		t.Errorf("TCP taken: %v", err)
	}
	// A public address that isn't the loopback stands for the host's first other address.
	s, err := New(Config{PublicIP: "203.0.113.7"})
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if ip := localIP(false); ip.To4() == nil {
		t.Errorf("local IP %v", ip)
	}

	// A peer id is used once.
	s = newSFU(t, Config{})
	join(t, s, "room", "ana", true)
	if err := s.Join("room", "ana-peer", "ana", domain.PeerEvents{}); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("the same peer twice: %v", err)
	}
	// An answer that isn't SDP is the client's mistake.
	bo := join(t, s, "room", "bo", false)
	if err := s.Answer(bo.id, "not sdp"); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("a bad answer: %v", err)
	}
	if udp, tcp := s.Ports(); udp == 0 || tcp == 0 {
		t.Errorf("ports %d, %d", udp, tcp)
	}
}

// A speaker's talking reaching a use case that is busy (a join or a kick holding its lock) doesn't hold up their
// packets.
func TestTalkingDoesntBlock(t *testing.T) {
	s := newSFU(t, Config{})
	busy := make(chan struct{})
	t.Cleanup(func() { close(busy) })
	c, err := sfutest.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	offers := make(chan string, 16)
	if err := s.Join("room", "ana-peer", "ana", domain.PeerEvents{Offer: func(sdp string) { offers <- sdp },
		Talking: func(bool) { <-busy }, Ended: func(error) {}}); err != nil {
		t.Fatal(err)
	}
	go func() {
		for sdp := range offers {
			if a, err := c.Answer(sdp); err == nil {
				_ = s.Answer("ana-peer", a)
			}
		}
	}()
	bo := join(t, s, "room", "bo", true)
	c.Talk(true)
	heardMore(t, bo, "ana", 50) // a second of audio past her first talking
}

// A bad answer keeps the offer wanted after the one it failed to answer.
func TestBadAnswerKeepsTheNextOffer(t *testing.T) {
	s := newSFU(t, Config{})
	bo := join(t, s, "room", "bo", false)
	p, err := s.peer(bo.id)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.negotiate(); err != nil { // wanted while the first offer waits
		t.Fatal(err)
	}
	if err := s.Answer(bo.id, "not sdp"); err == nil {
		t.Fatal("a bad answer taken")
	}
	bo.mu.Lock()
	first := bo.offers[0]
	bo.mu.Unlock()
	a, err := bo.Answer(first)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Answer(bo.id, a); err != nil {
		t.Fatal(err)
	}
	bo.mu.Lock()
	defer bo.mu.Unlock()
	if len(bo.offers) != 2 {
		t.Errorf("%d offers: the one wanted was lost", len(bo.offers))
	}
}
