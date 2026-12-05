package sfu

import (
	"errors"
	"net"
	"sync/atomic"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/sdp/v3"
	"github.com/pion/webrtc/v4"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// publish takes p's audio track, its only one: every other peer of the room hears it from now, and is offered again.
// Then it forwards the track until the peer closes.
func (s *SFU) publish(p *peer, t *webrtc.TrackRemote, recv *webrtc.RTPReceiver) {
	r := p.room
	r.mu.Lock()
	if p.publishing || p.closed.Load() || t.Kind() != webrtc.RTPCodecTypeAudio {
		r.mu.Unlock()
		// A track past the first, sent by a modified client on a transceiver meant to send to it: never read, it
		// would hold its buffers until the peer closes.
		_ = recv.Stop()
		return
	}
	p.publishing = true
	var others []*peer
	for _, q := range r.peers {
		if q != p {
			s.hear(q, p)
			others = append(others, q)
		}
	}
	r.mu.Unlock()
	go drain(func(b []byte) error { _, _, err := recv.Read(b); return err })
	for _, q := range others {
		if err := q.negotiate(); err != nil && !q.closed.Load() {
			s.o.Log.Warn("sfu: offer", "err", err)
		}
	}
	s.forward(p, t, extensionID(recv, sdp.AudioLevelURI))
}

// extensionID is the id the client gave the header extension uri, 0 for none.
func extensionID(recv *webrtc.RTPReceiver, uri string) uint8 {
	for _, e := range recv.GetParameters().HeaderExtensions {
		if e.URI == uri {
			return uint8(e.ID)
		}
	}
	return 0
}

// forward sends each of p's packets to the room's other peers who aren't deafened, unless p is muted or the meter
// refuses it. On the way it reads the audio level, to tell when p talks; a second without packets is quiet, and
// NoMedia without any ends p.
func (s *SFU) forward(p *peer, t *webrtc.TrackRemote, level uint8) {
	var talking bool
	var loud time.Time
	var m meter
	last := time.Now()
	// Talking goes out from a goroutine of its own, the latest value only: the use case it reaches takes locks a
	// join or a kick holds, and the packets don't wait for them.
	var shown atomic.Bool
	changed := make(chan struct{}, 1)
	defer close(changed)
	go func() {
		for range changed {
			p.ev.Talking(shown.Load())
		}
	}()
	setTalking := func(on bool) {
		if on != talking {
			talking = on
			shown.Store(on)
			select {
			case changed <- struct{}{}:
			default:
			}
		}
	}
	for {
		_ = t.SetReadDeadline(time.Now().Add(time.Second))
		pkt, _, err := t.ReadRTP()
		now := time.Now()
		if ne := net.Error(nil); errors.As(err, &ne) && ne.Timeout() {
			setTalking(false)
			if now.Sub(last) >= s.o.NoMedia {
				s.end(p, domain.ErrNoMedia)
				return
			}
			continue
		}
		if err != nil {
			return
		}
		last = now
		if !m.allow(now, pkt) {
			continue
		}
		if p.muted.Load() {
			setTalking(false)
			continue
		}
		if isLoud(pkt, level) {
			loud = now
		}
		setTalking(now.Sub(loud) < quiet)
		p.room.mu.RLock()
		for _, q := range p.room.peers {
			if q == p || q.deafened.Load() {
				continue
			}
			if o, ok := q.out[p.id]; ok {
				_ = o.track.WriteRTP(pkt)
			}
		}
		p.room.mu.RUnlock()
	}
}

// meter counts what a peer sent in the current second, so a modified client can't have the SFU send 24 copies of
// more than a voice needs.
type meter struct {
	window          time.Time
	packets, octets int
}

// allow is whether pkt may be forwarded: an Opus packet without padding, within the second's packets and bytes, its
// headers counted.
func (m *meter) allow(now time.Time, pkt *rtp.Packet) bool {
	if pkt.Padding || len(pkt.Payload) > maxOpusPayload {
		return false
	}
	if now.Sub(m.window) >= time.Second {
		m.window, m.packets, m.octets = now, 0, 0
	}
	m.packets++
	m.octets += pkt.MarshalSize()
	return m.packets <= maxPacketsPerSecond && m.octets <= maxBytesPerSecond
}

// isLoud is whether pkt's audio level, in the extension of id level, says it carries speech.
func isLoud(pkt *rtp.Packet, level uint8) bool {
	if level == 0 {
		return false
	}
	var a rtp.AudioLevelExtension
	b := pkt.GetExtension(level)
	return len(b) > 0 && a.Unmarshal(b) == nil && a.Level < loudLevel
}
