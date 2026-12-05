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
