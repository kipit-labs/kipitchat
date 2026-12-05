package sfu

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"runtime"
	"testing"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/stun/v4"
	"github.com/pion/webrtc/v4"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sfu/sfutest"
)

// stranger opens a TCP connection to the voice port from ip and sends a STUN binding naming no peer of the server's,
// as anyone on the internet may.
func stranger(t *testing.T, port int, ip net.IP) net.Conn {
	t.Helper()
	d := net.Dialer{LocalAddr: &net.TCPAddr{IP: ip}}
	c, err := d.Dial("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	m := stun.MustBuild(stun.TransactionID, stun.BindingRequest, stun.NewUsername(rand.Text()+":x"), stun.Fingerprint)
	if _, err := c.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(m.Raw))), m.Raw...)); err != nil {
		t.Fatal(err)
	}
	return c
}

// closedBy is whether the server closed c within d.
func closedBy(c net.Conn, d time.Duration) bool {
	_ = c.SetReadDeadline(time.Now().Add(d))
	_, err := c.Read(make([]byte, 64))
	return errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) || (err != nil && !isTimeout(err))
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// Strangers flooding the voice port's TCP side hold at most maxTCPConnsPerIP connections from one address, and lose
// them within stunWait: before, each held 3 goroutines and its buffers for 30 s.
func TestTCPFlood(t *testing.T) {
	s := newSFU(t, Config{})
	_, port := s.Ports()
	base := settled(t)
	var held []net.Conn
	for range maxTCPConnsPerIP + 20 {
		c := stranger(t, port, net.IPv4(127, 0, 0, 1))
		if !closedBy(c, 50*time.Millisecond) {
			held = append(held, c)
		}
	}
	if len(held) > maxTCPConnsPerIP {
		t.Errorf("%d connections held from one address", len(held))
	}
	if n := runtime.NumGoroutine() - base; n > 4*maxTCPConnsPerIP {
		t.Errorf("%d goroutines for the strangers", n)
	}
	start := time.Now()
	for _, c := range held {
		if !closedBy(c, stunWait+2*time.Second) {
			t.Fatal("a stranger's connection outlived stunWait")
		}
	}
	if d := time.Since(start); d > stunWait+2*time.Second {
		t.Errorf("released after %v", d)
	}
	if n := settled(t); n > base+2 {
		t.Errorf("%d goroutines left of the strangers", n-base)
	}
}

func TestCappedListener(t *testing.T) {
	inner, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	l := &capped{Listener: inner, total: 3, perIP: 2, ips: map[string]int{}}
	defer l.Close()
	accepted := make(chan net.Conn, 8)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			accepted <- c
		}
	}()
	dial := func(last byte) net.Conn {
		d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, last)}}
		c, err := d.Dial("tcp4", inner.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
	// Two from .2 (a third refused), one from .3 (a second refused: the total is reached).
	for i, ip := range []byte{2, 2, 2, 3, 3} {
		want := i == 2 || i == 4
		if refused := closedBy(dial(ip), 100*time.Millisecond); refused != want {
			t.Fatalf("connection %d, from .%d: refused %v with %d open", i, ip, refused, l.open())
		}
	}
	if l.open() != 3 {
		t.Fatalf("%d open", l.open())
	}
	// Closed, a connection gives its place back, once.
	c := <-accepted
	_ = c.Close()
	_ = c.Close()
	if l.open() != 2 {
		t.Errorf("%d open after a close", l.open())
	}
	if refused := closedBy(dial(4), 100*time.Millisecond); refused {
		t.Error("refused with a place free")
	}
}

func TestMeter(t *testing.T) {
	voice := func(payload, ext int) *rtp.Packet {
		p := &rtp.Packet{Header: rtp.Header{Version: 2}, Payload: make([]byte, payload)}
		if ext > 0 {
			_ = p.SetExtension(1, make([]byte, ext))
		}
		return p
	}
	at := time.Now()
	var m meter
	// Padding, and payloads no Opus packet has, never go.
	padded := voice(80, 0)
	padded.Padding, padded.PaddingSize = true, 200
	if m.allow(at, padded) || m.allow(at, voice(maxOpusPayload+1, 0)) || !m.allow(at, voice(maxOpusPayload, 0)) {
		t.Error("padding or size let through")
	}
	// 100 packets a second, not 101.
	m = meter{}
	n := 0
	for range 150 {
		if m.allow(at, voice(20, 0)) {
			n++
		}
	}
	if n != maxPacketsPerSecond {
		t.Errorf("%d packets in a second", n)
	}
	if !m.allow(at.Add(time.Second), voice(20, 0)) {
		t.Error("the next second refused")
	}
	// The bytes count the headers: big header extensions on small payloads hit the cap.
	m = meter{}
	n = 0
	for range 100 {
		if m.allow(at, voice(10, 200)) {
			n++
		}
	}
	if want := maxBytesPerSecond / voice(10, 200).MarshalSize(); n != want {
		t.Errorf("%d packets of big headers, want %d", n, want)
	}
}

// stopped is whether r is stopped: a read returns at once.
func stopped(r *webrtc.RTPReceiver) bool {
	done := make(chan error, 1)
	go func() { _, _, err := r.Read(make([]byte, 1500)); done <- err }()
	select {
	case err := <-done:
		return err != nil
	case <-time.After(200 * time.Millisecond):
		return false
	}
}

// A client sending a second track, on a transceiver the server sends on, gets it stopped: never read, its buffers
// would stay until the peer closes.
func TestExtraTrack(t *testing.T) {
	s := newSFU(t, Config{})
	for _, name := range []string{"bo", "cy"} {
		join(t, s, "room", name, true).Talk(true)
	}
	extra, err := webrtc.NewTrackLocalStaticRTP(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000,
		Channels: 2}, "extra", "extra")
	if err != nil {
		t.Fatal(err)
	}
	c, err := sfutest.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	offers := make(chan string, 16)
	if err := s.Join("room", "ana-peer", "ana", domain.PeerEvents{Offer: func(sdp string) { offers <- sdp },
		Talking: func(bool) {}, Ended: func(error) {}}); err != nil {
		t.Fatal(err)
	}
	go func() {
		first := true
		for sdp := range offers {
			// Her microphone in the first answer; the extra track in the next, on an m-line bringing her someone.
			if !first && len(c.PC.GetSenders()) == 1 {
				if _, err := c.PC.AddTrack(extra); err != nil {
					t.Error(err)
				}
			}
			first = false
			if a, err := c.Answer(sdp); err == nil {
				_ = s.Answer("ana-peer", a)
			}
		}
	}()
	c.Talk(true)
	dan := join(t, s, "room", "dan", true) // a new offer to Ana
	dan.Talk(true)
	heardMore(t, dan, "ana", 10)
	go func() {
		for i := range 200 {
			_ = extra.WriteRTP(&rtp.Packet{Header: rtp.Header{Version: 2, PayloadType: 111, SequenceNumber: uint16(i)},
				Payload: make([]byte, 80)})
			time.Sleep(10 * time.Millisecond)
		}
	}()
	p, err := s.peer("ana-peer")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the extra track stopped", func() bool {
		for _, r := range p.pc.GetReceivers() {
			if tr := r.Track(); tr != nil && tr.ID() == "extra" {
				return stopped(r)
			}
		}
		return false
	})
	heardMore(t, dan, "ana", 10) // her microphone still goes
}

func TestOutside(t *testing.T) {
	cand := func(ip string) string { return "candidate:1 1 udp 2130706431 " + ip + " 50000 typ host" }
	for ip, want := range map[string]bool{
		"198.51.100.4": true, "2001:db8::1": true, "10.0.0.2": false, "192.168.1.3": false, "172.16.0.9": false,
		"127.0.0.1": false, "169.254.1.1": false, "fe80::1": false, "fd00::1": false, "0.0.0.0": false,
		"abcd.local": false,
	} {
		if got := outside(cand(ip)); got != want {
			t.Errorf("%s: %v", ip, got)
		}
	}
	if outside("nonsense") {
		t.Error("nonsense taken")
	}
	// On a public address, the answer loses its candidates inside networks; on a private one, nothing is dropped.
	sdp := "v=0\r\na=" + cand("192.168.1.3") + "\r\na=" + cand("198.51.100.4") + "\r\na=mid:0\r\n"
	want := "v=0\r\na=" + cand("198.51.100.4") + "\r\na=mid:0\r\n"
	if got := (&SFU{public: true}).reachable(sdp); got != want {
		t.Errorf("public:\n%q", got)
	}
	if got := (&SFU{}).reachable(sdp); got != sdp {
		t.Errorf("private:\n%q", got)
	}
	if !public("203.0.113.7") || public("127.0.0.1") || public("10.1.2.3") || public("") {
		t.Error("public")
	}
}
