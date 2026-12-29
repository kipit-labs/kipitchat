// Package sfu is the voice SFU, on pion: each peer sends one Opus stream up, and it goes to the other peers of its room
// as it came, never decoded. All peers share one UDP port and one TCP port (ICE muxes), the server always offers, and
// only audio is negotiated. Screens go the same way, on connections of their own (screen.go).
package sfu

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/interceptor"
	"github.com/pion/logging"
	"github.com/pion/sdp/v3"
	"github.com/pion/webrtc/v4"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const (
	// maxCandidates is how many network paths a client may offer per peer; past it they're ignored.
	maxCandidates = 32
	// maxBytesPerSecond caps what a peer sends, headers included (128 kbit/s; the offer asks for 64 of Opus), and
	// maxPacketsPerSecond its packets (Opus sends 50, 100 at its shortest frames): past either, the second's other
	// packets are dropped.
	maxBytesPerSecond   = 16_000
	maxPacketsPerSecond = 100
	// maxOpusPayload is the biggest Opus packet (RFC 6716): a bigger payload isn't voice.
	maxOpusPayload = 1275
	// loudLevel is the audio level (-dBov, 0 the loudest, 127 silence) under which a packet counts as talking.
	loudLevel = 50
	// quiet is how long a peer stays shown talking after its last loud packet.
	quiet = 500 * time.Millisecond
	// gatherWait bounds the wait for the server's own candidates, which are only the muxes' ports.
	gatherWait = 5 * time.Second
)

var opus = webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2,
	SDPFmtpLine: "minptime=10;useinbandfec=1;maxaveragebitrate=64000"}

// Config sets up the SFU.
type Config struct {
	// Port is the UDP and the TCP port all voice goes through; 0 takes a free one of each (tests).
	Port int
	// PublicIP is the IPv4 address announced to clients in place of the host's own (a container's); "" announces the
	// host's addresses.
	PublicIP string
	Log      *slog.Logger
	// ScreenKbps is the most a shared screen may send, in kbit/s (2500).
	ScreenKbps int
	// ConnectTimeout is how long a peer has to connect (15 s); NoMedia how long it may send no audio (30 s).
	ConnectTimeout, NoMedia time.Duration
}

// SFU holds the rooms and their peers.
type SFU struct {
	api *webrtc.API
	udp net.PacketConn
	tcp net.Listener
	o   Config
	// public is a public address announced: the clients' internal addresses are none the server should check.
	public bool

	// shut is the SFU closing: the peers left aren't offered again.
	shut  atomic.Bool
	mu    sync.Mutex
	rooms map[string]*room
	peers map[string]*peer

	screens *screens
}

// room is the peers who hear each other.
type room struct {
	id string
	// mu guards peers and each peer's out and publishing: a packet goes out under its read lock.
	mu    sync.RWMutex
	peers map[string]*peer
}

type peer struct {
	id, user string
	room     *room
	pc       *webrtc.PeerConnection
	ev       domain.PeerEvents

	muted, deafened, connected, closed atomic.Bool
	candidates                         atomic.Int32
	// out are the tracks taking the others' audio to this peer, by their peer id.
	out map[string]out
	// publishing is whether its audio came: one track only.
	publishing bool
	// neg makes one negotiation at a time; again is one wanted while an offer waits for its answer.
	neg    sync.Mutex
	again  bool
	timers []*time.Timer
	ended  sync.Once
}

// out takes a peer's audio to another.
type out struct {
	track  *webrtc.TrackLocalStaticRTP
	sender *webrtc.RTPSender
}

// New listens on the voice port, UDP and TCP.
func New(c Config) (*SFU, error) {
	c.ConnectTimeout = cmpOr(c.ConnectTimeout, 15*time.Second)
	c.NoMedia = cmpOr(c.NoMedia, 30*time.Second)
	c.ScreenKbps = cmpOr(c.ScreenKbps, 2500)
	if c.Log == nil {
		c.Log = slog.Default()
	}
	m := &webrtc.MediaEngine{}
	if err := m.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: opus, PayloadType: 111}, webrtc.RTPCodecTypeAudio); err != nil {
		return nil, err
	}
	if err := m.RegisterHeaderExtension(webrtc.RTPHeaderExtensionCapability{URI: sdp.AudioLevelURI}, webrtc.RTPCodecTypeAudio); err != nil {
		return nil, err
	}
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{Port: c.Port})
	if err != nil {
		return nil, fmt.Errorf("voice port, UDP: %w", err)
	}
	tcp, err := net.ListenTCP("tcp4", &net.TCPAddr{Port: c.Port})
	if err != nil {
		_ = udp.Close()
		return nil, fmt.Errorf("voice port, TCP: %w", err)
	}
	// pion's own logs say "use of closed network connection" for each peer closed: what matters is logged here.
	quiet := &logging.DefaultLoggerFactory{DefaultLogLevel: logging.LogLevelDisabled, Writer: io.Discard}
	se := webrtc.SettingEngine{LoggerFactory: quiet}
	se.SetICEUDPMux(webrtc.NewICEUDPMux(quiet.NewLogger("ice"), udp))
	se.SetICETCPMux(tcpMux(tcp, quiet.NewLogger("ice")))
	se.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4, webrtc.NetworkTypeTCP4})
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	// Disconnected after 5 s without a word, failed 10 s later: a peer that lost its network for 15 s is left.
	se.SetICETimeouts(5*time.Second, 10*time.Second, 2*time.Second)
	if c.PublicIP != "" {
		ip := net.ParseIP(c.PublicIP)
		if err := se.SetICEAddressRewriteRules(webrtc.ICEAddressRewriteRule{External: []string{c.PublicIP},
			AsCandidateType: webrtc.ICECandidateTypeHost}); err != nil {
			_, _ = udp.Close(), tcp.Close()
			return nil, err
		}
		se.SetIncludeLoopbackCandidate(ip.IsLoopback())
		// Every host address would become the public one: candidates alike, each checked and each a goroutine. One is
		// enough, as the muxes listen on all of them.
		local := localIP(ip.IsLoopback())
		se.SetIPFilter(func(a net.IP) bool { return a.Equal(local) })
	}
	scr, err := newScreens(se)
	if err != nil {
		_, _ = udp.Close(), tcp.Close()
		return nil, err
	}
	return &SFU{api: webrtc.NewAPI(webrtc.WithMediaEngine(m), webrtc.WithSettingEngine(se),
		// No interceptors: no NACKs nor reports for audio, and fewer goroutines per track.
		webrtc.WithInterceptorRegistry(&interceptor.Registry{})), udp: udp, tcp: tcp, o: c, public: public(c.PublicIP),
		rooms: map[string]*room{}, peers: map[string]*peer{}, screens: scr}, nil
}

// localIP is the host address the public one stands for: its first IPv4 that isn't a loopback, or the loopback.
func localIP(loopback bool) net.IP {
	if addrs, err := net.InterfaceAddrs(); err == nil && !loopback {
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() {
				return n.IP
			}
		}
	}
	return net.IPv4(127, 0, 0, 1)
}

func cmpOr[T comparable](v, def T) T {
	var zero T
	if v == zero {
		return def
	}
	return v
}

// Ports are the UDP and TCP ports the SFU listens on.
func (s *SFU) Ports() (udp, tcp int) {
	return s.udp.LocalAddr().(*net.UDPAddr).Port, s.tcp.Addr().(*net.TCPAddr).Port
}

// Peers is how many peers are open.
func (s *SFU) Peers() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.peers)
}

// Close closes every peer and the voice port.
func (s *SFU) Close() error {
	s.shut.Store(true)
	s.mu.Lock()
	ids := make([]string, 0, len(s.peers))
	for id := range s.peers {
		ids = append(ids, id)
	}
	s.mu.Unlock()
	for _, id := range ids {
		s.Leave(id)
	}
	s.stopScreens()
	return errors.Join(s.udp.Close(), s.tcp.Close())
}

// Join opens the peer, which hears every peer of the room already sending, and offers.
func (s *SFU) Join(roomID, id, user string, ev domain.PeerEvents) error {
	pc, err := s.api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return err
	}
	if _, err := pc.AddTransceiverFromKind(webrtc.RTPCodecTypeAudio,
		webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionRecvonly}); err != nil {
		_ = pc.Close()
		return err
	}
	p := &peer{id: id, user: user, pc: pc, ev: ev, out: map[string]out{}}
	s.mu.Lock()
	if s.peers[id] != nil {
		s.mu.Unlock()
		_ = pc.Close()
		return fmt.Errorf("%w: peer %s", domain.ErrConflict, id)
	}
	r := s.rooms[roomID]
	if r == nil {
		r = &room{id: roomID, peers: map[string]*peer{}}
		s.rooms[roomID] = r
	}
	p.room = r
	s.peers[id] = p
	r.mu.Lock()
	r.peers[id] = p
	for _, q := range r.peers {
		if q.publishing {
			s.hear(p, q)
		}
	}
	r.mu.Unlock()
	p.timers = []*time.Timer{
		time.AfterFunc(s.o.ConnectTimeout, func() {
			if !p.connected.Load() {
				s.end(p, domain.ErrICEFailed)
			}
		}),
		time.AfterFunc(s.o.NoMedia, func() {
			r.mu.RLock()
			publishing := p.publishing
			r.mu.RUnlock()
			if !publishing {
				s.end(p, domain.ErrNoMedia)
			}
		}),
	}
	s.mu.Unlock()

	pc.OnTrack(func(t *webrtc.TrackRemote, recv *webrtc.RTPReceiver) { s.publish(p, t, recv) })
	pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		switch st {
		case webrtc.PeerConnectionStateConnected:
			p.connected.Store(true)
		case webrtc.PeerConnectionStateFailed:
			s.end(p, domain.ErrICEFailed)
		default:
		}
	})
	if err := p.negotiate(); err != nil {
		s.Leave(id)
		return err
	}
	return nil
}

// hear adds a track taking q's audio to p. Under p's room's lock.
func (s *SFU) hear(p, q *peer) {
	t, err := webrtc.NewTrackLocalStaticRTP(opus, "audio-"+q.id, q.user)
	if err != nil {
		s.o.Log.Error("sfu: track", "err", err)
		return
	}
	sender, err := p.pc.AddTrack(t)
	if err != nil {
		if !p.closed.Load() {
			s.o.Log.Warn("sfu: add track", "err", err)
		}
		return
	}
	p.out[q.id] = out{t, sender}
	// The client's reports on it: nothing uses them, but unread they'd pile up.
	go drain(func(b []byte) error { _, _, err := sender.Read(b); return err })
}

// drain reads until read fails: the track or the peer closed.
func drain(read func([]byte) error) {
	b := make([]byte, 1500)
	for {
		if read(b) != nil {
			return
		}
	}
}

// negotiate offers p's client what it now sends and hears; once the answer to the offer before it came.
func (p *peer) negotiate() error {
	p.neg.Lock()
	defer p.neg.Unlock()
	if p.closed.Load() {
		return nil
	}
	if p.pc.SignalingState() != webrtc.SignalingStateStable {
		p.again = true
		return nil
	}
	sdp, err := offer(p.pc)
	if err == nil {
		p.ev.Offer(sdp)
	}
	return err
}

// offer is pc's next offer, with the server's candidates: it sends none apart.
func offer(pc *webrtc.PeerConnection) (string, error) {
	o, err := pc.CreateOffer(nil)
	if err != nil {
		return "", err
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(o); err != nil {
		return "", err
	}
	select {
	case <-gathered:
	case <-time.After(gatherWait):
	}
	return pc.LocalDescription().SDP, nil
}

func (s *SFU) peer(id string) (*peer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.peers[id]; p != nil {
		return p, nil
	}
	return nil, domain.ErrNotFound
}

// Answer is the client's answer to the last offer; an offer wanted meanwhile goes out after it.
func (s *SFU) Answer(id, sdp string) error {
	p, err := s.peer(id)
	if err != nil {
		return err
	}
	p.neg.Lock()
	err = p.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: s.reachable(sdp)})
	again := p.again
	if err == nil { // a bad answer leaves the offer waiting, and the one wanted after it
		p.again = false
	}
	p.neg.Unlock()
	if err != nil {
		return fmt.Errorf("%w: answer: %w", domain.ErrInvalid, err)
	}
	if again {
		return p.negotiate()
	}
	return nil
}

// Candidate adds a path of the client's; past maxCandidates, one inside a network (see outside) or one pion can't
// use, it is ignored.
func (s *SFU) Candidate(id string, c domain.ICECandidate) error {
	p, err := s.peer(id)
	if err != nil {
		return err
	}
	s.addCandidate(p.pc, &p.candidates, c)
	return nil
}

func (s *SFU) addCandidate(pc *webrtc.PeerConnection, had *atomic.Int32, c domain.ICECandidate) {
	if had.Add(1) > maxCandidates || (s.public && !outside(c.Candidate)) {
		return
	}
	if err := pc.AddICECandidate(webrtc.ICECandidateInit{Candidate: c.Candidate, SDPMid: c.SDPMid,
		SDPMLineIndex: c.SDPMLineIndex, UsernameFragment: c.UsernameFragment}); err != nil {
		s.o.Log.Debug("sfu: candidate", "err", err)
	}
}

// Mute sets what of p's is forwarded: nothing of its audio when muted, nothing to it when deafened.
func (s *SFU) Mute(id string, muted, deafened bool) error {
	p, err := s.peer(id)
	if err != nil {
		return err
	}
	p.muted.Store(muted)
	p.deafened.Store(deafened)
	return nil
}

// end leaves p, which the SFU closes on its own, and tells why once.
func (s *SFU) end(p *peer, err error) {
	p.ended.Do(func() {
		s.Leave(p.id)
		go p.ev.Ended(err)
	})
}

// Leave closes the peer: its track leaves the others, who are offered again, and it hears nothing more.
func (s *SFU) Leave(id string) {
	s.mu.Lock()
	p := s.peers[id]
	if p == nil {
		s.mu.Unlock()
		return
	}
	delete(s.peers, id)
	r := p.room
	r.mu.Lock()
	p.closed.Store(true)
	delete(r.peers, id)
	var others []*peer
	for _, q := range r.peers {
		if o, ok := q.out[id]; ok {
			delete(q.out, id)
			if err := q.pc.RemoveTrack(o.sender); err != nil && !q.closed.Load() {
				s.o.Log.Warn("sfu: remove track", "err", err)
			}
			others = append(others, q)
		}
	}
	if len(r.peers) == 0 {
		delete(s.rooms, r.id)
	}
	r.mu.Unlock()
	s.mu.Unlock()
	for _, t := range p.timers {
		t.Stop()
	}
	if err := p.pc.Close(); err != nil {
		s.o.Log.Debug("sfu: close", "err", err)
	}
	for _, q := range others {
		if s.shut.Load() {
			return
		}
		if err := q.negotiate(); err != nil && !q.closed.Load() {
			s.o.Log.Warn("sfu: offer", "err", err)
		}
	}
}
