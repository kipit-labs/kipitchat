package sfu

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sfu/sfutest"
)

// viewer is a client's end of a screen, signalled straight to the SFU, and what the SFU told of it.
type viewer struct {
	*sfutest.Screen
	id    string
	offer chan string
	ended chan error
}

// screenOf opens a screen, shared or, of not "", watching the one of that id; its client answers.
func screenOf(t *testing.T, s *SFU, id, of string, networks ...webrtc.NetworkType) *viewer {
	t.Helper()
	c, err := sfutest.NewScreen(of == "", networks...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	v := &viewer{Screen: c, id: id, offer: make(chan string, 1), ended: make(chan error, 1)}
	ev := domain.ScreenEvents{Offer: func(sdp string) { v.offer <- sdp }, Ended: func(err error) { v.ended <- err }}
	if of == "" {
		err = s.Share(id, ev)
	} else {
		err = s.Watch(id, of, ev)
	}
	if err != nil {
		t.Fatal(err)
	}
	sdp := <-v.offer
	v.offer <- sdp // for a test that reads it
	a, err := c.Answer(sdp)
	if err == nil {
		err = s.AnswerScreen(id, a)
	}
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// seesMore waits until v got n more packets than now.
func seesMore(t *testing.T, v *viewer, n int) {
	t.Helper()
	from, _ := v.Seen()
	waitFor(t, v.id+" seeing", func() bool { got, _ := v.Seen(); return got >= from+n })
}

// A screen reaches those who watch it and no one else, over UDP and TCP, each starting from a whole picture; it is offered
// with its bitrate, and closed for all at once.
func TestScreen(t *testing.T) {
	s := newSFU(t, Config{ScreenKbps: 1500})
	ana := screenOf(t, s, "ana", "")
	offer := <-ana.offer
	if !strings.Contains(offer, "\r\nb=AS:1500\r\nb=TIAS:1500000\r\n") || strings.Contains(offer, "m=audio") || !strings.Contains(offer, "a=recvonly") {
		t.Errorf("offer to the sharer:\n%s", offer)
	}
	ana.Play(1000)
	other := screenOf(t, s, "other", "")
	other.Play(1000)
	bo := screenOf(t, s, "bo", "ana")
	cy := screenOf(t, s, "cy", "ana", webrtc.NetworkTypeTCP4)
	seesMore(t, bo, 30)
	seesMore(t, cy, 30)
	waitFor(t, "a whole picture asked for", func() bool { return ana.Asked.Load() > 0 })
	if other.Asked.Load() != 0 {
		t.Error("the other screen, unwatched, was asked for a picture")
	}

	s.StopScreen("cy")
	s.StopScreen("cy") // twice is nothing
	n, _ := cy.Seen()
	seesMore(t, bo, 30)
	if got, _ := cy.Seen(); got-n > 5 { // what was on its way
		t.Errorf("Cy got %d packets once stopped", got-n)
	}
	s.StopScreen("ana")
	waitFor(t, "Bo's connection closed", func() bool { return bo.PC.ConnectionState() != webrtc.PeerConnectionStateConnected })
	if n := s.Screens(); n != 1 {
		t.Errorf("%d screens", n)
	}
	select {
	case err := <-bo.ended: // the caller stopped it: it knows
		t.Errorf("told %v", err)
	default:
	}
	nothing := domain.ScreenEvents{}
	for what, err := range map[string]error{"watch a screen gone": s.Watch("x", "ana", nothing), "answer": s.AnswerScreen("bo", "v=0"),
		"candidate": s.ScreenCandidate("bo", domain.ICECandidate{})} {
		if !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: %v", what, err)
		}
	}
	dee := screenOf(t, s, "dee", "other")
	seesMore(t, dee, 5)
	if err := s.Watch("x", "dee", nothing); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("watching one who watches: %v", err)
	}
	if err := s.Share("dee", nothing); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("an id taken: %v", err)
	}
	if err := s.AnswerScreen("dee", "nonsense"); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("a bad answer: %v", err)
	}
}

// A packet lost comes again, from what the screen keeps: as many as a tenth of what the watcher gets.
func TestScreenResends(t *testing.T) {
	s := newSFU(t, Config{})
	ana := screenOf(t, s, "ana", "")
	ana.Play(1000)
	bo := screenOf(t, s, "bo", "ana")
	seesMore(t, bo, 20)
	_, seq := bo.Seen()
	if err := bo.Ask(seq); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the packet again", func() bool { return bo.Times(seq) == 2 })
	for range 500 {
		if err := bo.Ask(seq); err != nil {
			t.Fatal(err)
		}
	}
	before := ana.Asked.Load()
	waitFor(t, "another whole picture", func() bool { _ = bo.NeedPicture(); return ana.Asked.Load() > before }) // the 500 are read
	if n := bo.Times(seq); n > 250 {
		t.Errorf("sent %d times", n)
	}
}

// A watcher whose link loses too much stops watching, told why; the screen goes on for the others.
func TestScreenSlow(t *testing.T) {
	s := newSFU(t, Config{})
	ana := screenOf(t, s, "ana", "")
	ana.Play(1000)
	bo, cy := screenOf(t, s, "bo", "ana"), screenOf(t, s, "cy", "ana")
	seesMore(t, bo, 5)
	seesMore(t, cy, 5)
	var err error
	waitFor(t, "Bo's end", func() bool {
		_, _ = bo.Report(100), cy.Report(slowLoss-1)
		select {
		case err = <-bo.ended:
			return true
		default:
			return false
		}
	})
	if !errors.Is(err, domain.ErrScreenSlow) {
		t.Errorf("ended with %v", err)
	}
	seesMore(t, cy, 20)
}

func TestSlowness(t *testing.T) {
	var s slowness
	at := time.Now()
	for i, tc := range []struct {
		lost uint8
		past bool
	}{{255, false}, {255, false}, {0, false}, {slowLoss, false}, {30, false}, {255, false}, {30, true}} {
		if got := s.past(at.Add(time.Duration(i)*time.Second), tc.lost); got != tc.past {
			t.Errorf("second %d, %d lost: %v", i, tc.lost, got)
		}
	}
}

func TestScreenMeter(t *testing.T) {
	m := screenMeter{limit: 1000}
	at := time.Now()
	if !m.allow(at, 600) || !m.allow(at, 400) || m.allow(at, 1) || !m.allow(at.Add(screenWindow), 1000) {
		t.Error("the window's bytes")
	}
}

// A screen whose client doesn't answer ends.
func TestScreenEnds(t *testing.T) {
	s := newSFU(t, Config{ConnectTimeout: 200 * time.Millisecond})
	ended := make(chan error, 1)
	if err := s.Share("ana", domain.ScreenEvents{Offer: func(string) {}, Ended: func(err error) { ended <- err }}); err != nil {
		t.Fatal(err)
	}
	if err := <-ended; !errors.Is(err, domain.ErrScreenFailed) {
		t.Errorf("unanswered: %v", err)
	}
	if n := s.Screens(); n != 0 {
		t.Errorf("%d screens", n)
	}
}
