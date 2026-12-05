package sfu

import (
	"net"
	"strings"
	"sync"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/logging"
)

const (
	// maxTCPConns and maxTCPConnsPerIP cap the voice port's TCP connections, which anyone may open: past them a new
	// one is closed at once. A browser falls back to TCP with one connection per call.
	maxTCPConns      = 256
	maxTCPConnsPerIP = 16
	// stunWait is how long a TCP connection has to send a STUN binding for a peer of the server's before it's closed.
	stunWait = 3 * time.Second
	// tcpWriteBuffer bounds what waits to go out to a slow TCP peer (about a second of 24 streams).
	tcpWriteBuffer = 256 << 10
)

// tcpMux is the ICE TCP mux of the voice port, on a listener that caps connections. pion's defaults keep a
// connection 30 s, even one whose STUN names no peer of ours, each with its goroutines.
func tcpMux(l net.Listener, log logging.LeveledLogger) ice.TCPMux {
	return ice.NewTCPMuxDefault(ice.TCPMuxParams{
		Listener:                     &capped{Listener: l, total: maxTCPConns, perIP: maxTCPConnsPerIP, ips: map[string]int{}},
		Logger:                       log,
		ReadBufferSize:               8,
		WriteBufferSize:              tcpWriteBuffer,
		FirstStunBindTimeout:         stunWait,
		AliveDurationForConnFromStun: stunWait,
	})
}

// capped is a listener holding at most total connections, perIP from one address.
type capped struct {
	net.Listener
	total, perIP int

	mu  sync.Mutex
	n   int
	ips map[string]int
}

func (l *capped) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		ip, _, _ := net.SplitHostPort(c.RemoteAddr().String())
		l.mu.Lock()
		if l.n >= l.total || l.ips[ip] >= l.perIP {
			l.mu.Unlock()
			_ = c.Close()
			continue
		}
		l.n++
		l.ips[ip]++
		l.mu.Unlock()
		return &cappedConn{Conn: c, l: l, ip: ip}, nil
	}
}

// open is how many connections are held.
func (l *capped) open() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.n
}

// cappedConn gives its place back when closed.
type cappedConn struct {
	net.Conn
	l    *capped
	ip   string
	once sync.Once
}

func (c *cappedConn) Close() error {
	c.once.Do(func() {
		c.l.mu.Lock()
		c.l.n--
		if c.l.ips[c.ip]--; c.l.ips[c.ip] == 0 {
			delete(c.l.ips, c.ip)
		}
		c.l.mu.Unlock()
	})
	return c.Conn.Close()
}

// public is whether ip is an address of the internet's, not of a private network or the host.
func public(ip string) bool {
	a := net.ParseIP(ip)
	return a != nil && a.IsGlobalUnicast() && !a.IsPrivate()
}

// outside is whether a client's ICE candidate is an address of the internet's. The server, on a public address,
// checks no other: they would point its STUN at the networks it sits in. A client behind them still connects, by
// its own checks (peer-reflexive).
func outside(candidate string) bool {
	c, err := ice.UnmarshalCandidate(candidate)
	return err == nil && public(c.Address())
}

// reachable is a client's SDP without the candidates the server doesn't check (see outside), on a public address.
func (s *SFU) reachable(sdp string) string {
	if !s.public {
		return sdp
	}
	lines := strings.SplitAfter(sdp, "\n")
	kept := lines[:0]
	for _, l := range lines {
		if c, ok := strings.CutPrefix(strings.TrimRight(l, "\r\n"), "a="); !ok || !strings.HasPrefix(c, "candidate:") || outside(c) {
			kept = append(kept, l)
		}
	}
	return strings.Join(kept, "")
}
