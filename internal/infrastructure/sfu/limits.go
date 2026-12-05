package sfu

import (
	"net"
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
