package sfu

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/nack"
	"github.com/pion/interceptor/pkg/twcc"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/sdp/v3"
	"github.com/pion/webrtc/v4"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const (
	// recentPackets is how many of a screen's last packets are kept, for those a watcher lost: about 2 s, 0.7 MB. Kept once
	// a screen, where pion's own would be once a watcher.
	recentPackets = 512
	// keyframeEvery is how often a screen's browser is asked for a whole picture, which a watcher starts from.
	keyframeEvery = time.Second
	// screenWindow is what a screen's bitrate is counted over: a whole picture takes many times its share of a second.
	screenWindow = 4 * time.Second
	// A watcher reporting slowLoss of its packets lost (of 256) for slowFor has a link too poor for the screen, which would
	// take the voices with it: it stops watching.
	slowLoss = 26
	slowFor  = 3 * time.Second
)

// vp8 is the one codec every browser sends and takes (RFC 7742), H.264 being absent from some.
var vp8 = webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8, ClockRate: 90000,
	RTCPFeedback: []webrtc.RTCPFeedback{{Type: "nack"}, {Type: "nack", Parameter: "pli"}}}

// screens are the screens shared and watched. Each is a connection of its own, offered once: the voices' never change for
// one, and a video packet late over TCP doesn't hold them back.
type screens struct {
	// up is for the screens clients send: it asks for the packets lost, and reports when each came, from which the
	// browser finds the bitrate its link takes. down, for those they watch, does neither.
	up, down *webrtc.API
	mu       sync.Mutex
	open     map[string]*screen
}

// screen is one shared, or one watched.
type screen struct {
	id         string
	pc         *webrtc.PeerConnection
	ev         domain.ScreenEvents
	connected  atomic.Bool
	candidates atomic.Int32
	timer      *time.Timer
	ended      sync.Once

	// of is the screen this one watches, nil for one shared; track takes it to the client.
	of    *screen
	track *webrtc.TrackLocalStaticRTP
	// sent and resent are the packets since the client's last report.
	sent, resent atomic.Int32

	// mu guards what a shared one has: who watches, its last packets, by sequence number, its video's id, and when a whole
	// picture was last asked for.
	mu       sync.Mutex
	watchers map[string]*screen
	recent   [recentPackets]*rtp.Packet
	ssrc     uint32
	asked    time.Time
}

func newScreens(se webrtc.SettingEngine) (*screens, error) {
	lost, err := nack.NewGeneratorInterceptor(nack.GeneratorMaxNacksPerPacket(10))
	if err != nil {
		return nil, err
	}
	arrivals, err := twcc.NewSenderInterceptor()
	if err != nil {
		return nil, err
	}
	asks := &interceptor.Registry{}
	asks.Add(lost)
	asks.Add(arrivals)
	up, down := &webrtc.MediaEngine{}, &webrtc.MediaEngine{}
	reported := vp8
	reported.RTCPFeedback = append([]webrtc.RTCPFeedback{{Type: webrtc.TypeRTCPFBTransportCC}}, vp8.RTCPFeedback...)
	if err := errors.Join(
		up.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: reported, PayloadType: 96}, webrtc.RTPCodecTypeVideo),
		up.RegisterHeaderExtension(webrtc.RTPHeaderExtensionCapability{URI: sdp.TransportCCURI}, webrtc.RTPCodecTypeVideo),
		down.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: vp8, PayloadType: 96}, webrtc.RTPCodecTypeVideo),
	); err != nil {
		return nil, err
	}
	api := func(m *webrtc.MediaEngine, r *interceptor.Registry) *webrtc.API {
		return webrtc.NewAPI(webrtc.WithMediaEngine(m), webrtc.WithSettingEngine(se), webrtc.WithInterceptorRegistry(r))
	}
	return &screens{up: api(up, asks), down: api(down, &interceptor.Registry{}), open: map[string]*screen{}}, nil
}

// Share opens a screen the client sends, and offers.
func (s *SFU) Share(id string, ev domain.ScreenEvents) error {
	pc, err := s.screens.up.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return err
	}
	c := &screen{id: id, pc: pc, ev: ev, watchers: map[string]*screen{}}
	if _, err := pc.AddTransceiverFromKind(webrtc.RTPCodecTypeVideo,
		webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionRecvonly}); err != nil {
		_ = pc.Close()
		return err
	}
	var once sync.Once
	pc.OnTrack(func(t *webrtc.TrackRemote, recv *webrtc.RTPReceiver) {
		first := false
		once.Do(func() { first = true })
		if !first { // a modified client's: unread, it would hold its buffers until the end
			_ = recv.Stop()
			return
		}
		go drain(func(b []byte) error { _, _, err := recv.Read(b); return err })
		s.forwardScreen(c, t)
	})
	return s.openScreen(c)
}

// Watch opens a screen that takes the one shared as of to the client, and offers.
func (s *SFU) Watch(id, of string, ev domain.ScreenEvents) error {
	shared, err := s.screen(of)
	if err != nil || shared.of != nil {
		return domain.ErrNotFound
	}
	pc, err := s.screens.down.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return err
	}
	c := &screen{id: id, pc: pc, ev: ev, of: shared}
	var out *webrtc.RTPTransceiver
	c.track, err = webrtc.NewTrackLocalStaticRTP(vp8, "screen", "screen-"+of)
	if err == nil {
		out, err = pc.AddTransceiverFromTrack(c.track, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionSendonly})
	}
	if err != nil {
		_ = pc.Close()
		return err
	}
	go s.reports(c, out.Sender())
	return s.openScreen(c)
}

// openScreen has c known, and offered to its client.
func (s *SFU) openScreen(c *screen) error {
	s.screens.mu.Lock()
	if s.screens.open[c.id] != nil {
		s.screens.mu.Unlock()
		_ = c.pc.Close()
		return fmt.Errorf("%w: screen %s", domain.ErrConflict, c.id)
	}
	s.screens.open[c.id] = c
	c.timer = time.AfterFunc(s.o.ConnectTimeout, func() {
		if !c.connected.Load() {
			s.endScreen(c, domain.ErrScreenFailed)
		}
	})
	s.screens.mu.Unlock()
	c.pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		switch st {
		case webrtc.PeerConnectionStateConnected:
			c.connected.Store(true)
			if c.of != nil {
				s.watching(c)
			}
		case webrtc.PeerConnectionStateFailed:
			s.endScreen(c, domain.ErrScreenFailed)
		default:
		}
	})
	sdp, err := offer(c.pc)
	if err != nil {
		s.StopScreen(c.id)
		return err
	}
	if c.of == nil {
		sdp = limited(sdp, s.o.ScreenKbps)
	}
	c.ev.Offer(sdp)
	return nil
}

// limited is a video offer telling the browser the most it may send, in kbit/s: Chromium and Safari read AS, Firefox TIAS.
func limited(sdp string, kbps int) string {
	before, video, _ := strings.Cut(sdp, "\r\nc=")
	address, rest, _ := strings.Cut(video, "\r\n")
	return fmt.Sprintf("%s\r\nc=%s\r\nb=AS:%d\r\nb=TIAS:%d\r\n%s", before, address, kbps, kbps*1000, rest)
}

// watching has c, connected, get the packets of the screen it watches, from a whole picture on.
func (s *SFU) watching(c *screen) {
	s.screens.mu.Lock()
	defer s.screens.mu.Unlock()
	if s.screens.open[c.id] != c {
		return
	}
	c.of.mu.Lock()
	c.of.watchers[c.id] = c
	c.of.mu.Unlock()
	c.of.wholePicture()
}

// wholePicture asks a shared screen's browser for one, unless it just was: a watcher still without asks again.
func (c *screen) wholePicture() {
	c.mu.Lock()
	ssrc, wait := c.ssrc, time.Since(c.asked) < keyframeEvery
	if ssrc != 0 && !wait {
		c.asked = time.Now()
	}
	c.mu.Unlock()
	if ssrc != 0 && !wait {
		_ = c.pc.WriteRTCP([]rtcp.Packet{&rtcp.PictureLossIndication{MediaSSRC: ssrc}})
	}
}

// forwardScreen sends each of a shared screen's packets to those who watch it, as it came, until it closes.
func (s *SFU) forwardScreen(c *screen, t *webrtc.TrackRemote) {
	c.mu.Lock()
	c.ssrc = uint32(t.SSRC())
	c.mu.Unlock()
	m := screenMeter{limit: s.o.ScreenKbps * 1000 / 8 * int(screenWindow/time.Second) * 3 / 2}
	for {
		pkt, _, err := t.ReadRTP()
		if err != nil {
			return
		}
		if !m.allow(time.Now(), pkt.MarshalSize()) {
			continue
		}
		pkt.Extension, pkt.Extensions = false, nil // between the sharer's browser and the server
		c.mu.Lock()
		c.recent[pkt.SequenceNumber%recentPackets] = pkt
		for _, w := range c.watchers {
			w.sent.Add(1)
			_ = w.track.WriteRTP(pkt)
		}
		c.mu.Unlock()
	}
}

// screenMeter counts a screen's bytes in the current window: past limit, which a browser told of its bitrate stays well
// under, the window's other packets are dropped.
type screenMeter struct {
	window        time.Time
	octets, limit int
}

func (m *screenMeter) allow(now time.Time, octets int) bool {
	if now.Sub(m.window) >= screenWindow {
		m.window, m.octets = now, 0
	}
	m.octets += octets
	return m.octets <= m.limit
}

// reports reads what a watcher's browser says of the screen it gets: packets it lost, a whole picture it needs, and how
// much it loses, which ends its watching when its link is too poor.
func (s *SFU) reports(c *screen, sender *webrtc.RTPSender) {
	var slow slowness
	for {
		pkts, _, err := sender.ReadRTCP()
		if err != nil {
			return
		}
		for _, p := range pkts {
			switch p := p.(type) {
			case *rtcp.PictureLossIndication:
				c.of.wholePicture()
			case *rtcp.TransportLayerNack:
				for _, n := range p.Nacks {
					n.Range(func(seq uint16) bool { c.resend(seq); return true })
				}
			case *rtcp.ReceiverReport:
				for _, r := range p.Reports {
					c.sent.Store(0)
					c.resent.Store(0)
					if slow.past(time.Now(), r.FractionLost) {
						s.endScreen(c, domain.ErrScreenSlow)
						return
					}
				}
			}
		}
	}
}

// resend sends a packet the watcher lost again: up to a tenth of what it was sent since its last report, as on a full
// link more would only lose more.
func (c *screen) resend(seq uint16) {
	if c.resent.Load() > c.sent.Load()/10+10 {
		return
	}
	c.of.mu.Lock()
	pkt := c.of.recent[seq%recentPackets]
	c.of.mu.Unlock()
	if pkt != nil && pkt.SequenceNumber == seq {
		c.resent.Add(1)
		_ = c.track.WriteRTP(pkt)
	}
}

// slowness is since when a watcher's reports are all bad.
type slowness struct{ since time.Time }

// past is whether they have been for slowFor, now that one says lost of 256 packets were.
func (s *slowness) past(now time.Time, lost uint8) bool {
	if lost < slowLoss {
		s.since = time.Time{}
	} else if s.since.IsZero() {
		s.since = now
	}
	return !s.since.IsZero() && now.Sub(s.since) >= slowFor
}

func (s *SFU) screen(id string) (*screen, error) {
	s.screens.mu.Lock()
	defer s.screens.mu.Unlock()
	if c := s.screens.open[id]; c != nil {
		return c, nil
	}
	return nil, domain.ErrNotFound
}

// AnswerScreen is the client's answer to the screen's offer.
func (s *SFU) AnswerScreen(id, sdp string) error {
	c, err := s.screen(id)
	if err != nil {
		return err
	}
	if err := c.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: s.reachable(sdp)}); err != nil {
		return fmt.Errorf("%w: answer: %w", domain.ErrInvalid, err)
	}
	return nil
}

// ScreenCandidate adds a path of the client's to a screen's connection, as Candidate does to a peer's.
func (s *SFU) ScreenCandidate(id string, ic domain.ICECandidate) error {
	c, err := s.screen(id)
	if err == nil {
		s.addCandidate(c.pc, &c.candidates, ic)
	}
	return err
}

// endScreen closes c, which the SFU does on its own, and tells why once.
func (s *SFU) endScreen(c *screen, err error) {
	c.ended.Do(func() {
		s.StopScreen(c.id)
		go c.ev.Ended(err)
	})
}

// StopScreen closes the screen: one watched gets no packet more, one shared goes for all who watch it.
func (s *SFU) StopScreen(id string) {
	s.screens.mu.Lock()
	c := s.screens.open[id]
	if c == nil {
		s.screens.mu.Unlock()
		return
	}
	shut := []*screen{c}
	if c.of == nil {
		for _, w := range s.screens.open {
			if w.of == c {
				shut = append(shut, w)
			}
		}
	}
	for _, c := range shut {
		delete(s.screens.open, c.id)
		if c.of != nil {
			c.of.mu.Lock()
			delete(c.of.watchers, c.id)
			c.of.mu.Unlock()
		}
		c.timer.Stop()
	}
	s.screens.mu.Unlock()
	for _, c := range shut {
		if err := c.pc.Close(); err != nil {
			s.o.Log.Debug("sfu: close a screen", "err", err)
		}
	}
}

// stopScreens closes them all.
func (s *SFU) stopScreens() {
	s.screens.mu.Lock()
	ids := slices.Collect(maps.Keys(s.screens.open))
	s.screens.mu.Unlock()
	for _, id := range ids {
		s.StopScreen(id)
	}
}

// Screens is how many screens are open, shared or watched.
func (s *SFU) Screens() int {
	s.screens.mu.Lock()
	defer s.screens.mu.Unlock()
	return len(s.screens.open)
}
