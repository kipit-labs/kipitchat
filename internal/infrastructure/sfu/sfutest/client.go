// Package sfutest is a voice client on pion for tests: it answers the SFU's offers, sends Opus-looking packets
// with an audio level, and notes whose audio it hears.
package sfutest

import (
	"io"
	"net"
	"sync"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/interceptor"
	"github.com/pion/logging"
	"github.com/pion/rtp"
	"github.com/pion/sdp/v3"
	"github.com/pion/webrtc/v4"
)

// Client is one person's browser.
type Client struct {
	PC    *webrtc.PeerConnection
	track *webrtc.TrackLocalStaticRTP
	added bool
	level uint8 // the audio level extension's id, once negotiated
	seq   uint16
	mu    sync.Mutex
	heard map[string]int // packets heard, by the stream (user) they came in
	// Heard gets the stream id of each packet heard, if anyone reads it.
	Heard chan string
	stop  chan struct{}
}

// New is a client using the networks given (UDP4 by default).
func New(networks ...webrtc.NetworkType) (*Client, error) {
	if len(networks) == 0 {
		networks = []webrtc.NetworkType{webrtc.NetworkTypeUDP4}
	}
	m := &webrtc.MediaEngine{}
	if err := m.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus,
		ClockRate: 48000, Channels: 2}, PayloadType: 111}, webrtc.RTPCodecTypeAudio); err != nil {
		return nil, err
	}
	if err := m.RegisterHeaderExtension(webrtc.RTPHeaderExtensionCapability{URI: sdp.AudioLevelURI}, webrtc.RTPCodecTypeAudio); err != nil {
		return nil, err
	}
	pc, err := connection(m, networks)
	if err != nil {
		return nil, err
	}
	track, err := webrtc.NewTrackLocalStaticRTP(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2},
		"mic", "me")
	if err != nil {
		return nil, err
	}
	c := &Client{PC: pc, track: track, heard: map[string]int{}, Heard: make(chan string, 1024), stop: make(chan struct{})}
	pc.OnTrack(func(t *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		for {
			if _, _, err := t.ReadRTP(); err != nil {
				return
			}
			c.mu.Lock()
			c.heard[t.StreamID()]++
			c.mu.Unlock()
			select {
			case c.Heard <- t.StreamID():
			default:
			}
		}
	})
	return c, nil
}

// connection is a browser's, with m's codecs, on networks.
func connection(m *webrtc.MediaEngine, networks []webrtc.NetworkType) (*webrtc.PeerConnection, error) {
	se := webrtc.SettingEngine{LoggerFactory: &logging.DefaultLoggerFactory{DefaultLogLevel: logging.LogLevelDisabled, Writer: io.Discard}}
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	se.SetNetworkTypes(networks)
	// From the loopback only, as a phone has a candidate or two: every address of a test machine would make it check
	// dozens of paths.
	se.SetIncludeLoopbackCandidate(true)
	se.SetIPFilter(func(ip net.IP) bool { return ip.IsLoopback() })
	se.DisableSRTPReplayProtection(true) // a packet sent again is counted
	return webrtc.NewAPI(webrtc.WithMediaEngine(m), webrtc.WithSettingEngine(se),
		webrtc.WithInterceptorRegistry(&interceptor.Registry{})).NewPeerConnection(webrtc.Configuration{})
}

// Answer answers the server's offer, sending the microphone the first time; the answer carries the client's
// candidates.
func (c *Client) Answer(offer string) (string, error) {
	if err := c.PC.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		return "", err
	}
	if !c.added {
		c.added = true
		sender, err := c.PC.AddTrack(c.track)
		if err != nil {
			return "", err
		}
		go func() {
			b := make([]byte, 1500)
			for {
				if _, _, err := sender.Read(b); err != nil {
					return
				}
			}
		}()
		defer func() {
			for _, e := range sender.GetParameters().HeaderExtensions {
				if e.URI == sdp.AudioLevelURI {
					c.mu.Lock()
					c.level = uint8(e.ID)
					c.mu.Unlock()
				}
			}
		}()
	}
	return answer(c.PC)
}

// answer is pc's answer to the offer it has.
func answer(pc *webrtc.PeerConnection) (string, error) {
	a, err := pc.CreateAnswer(nil)
	if err != nil {
		return "", err
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(a); err != nil {
		return "", err
	}
	<-gathered
	return pc.LocalDescription().SDP, nil
}

// Send sends one 20 ms packet, loud or quiet.
func (c *Client) Send(loud bool) error {
	c.mu.Lock()
	c.seq++
	pkt := &rtp.Packet{Header: rtp.Header{Version: 2, PayloadType: 111, SequenceNumber: c.seq, Timestamp: uint32(c.seq) * 960},
		Payload: make([]byte, 80)}
	level := c.level
	c.mu.Unlock()
	if level != 0 {
		a := rtp.AudioLevelExtension{Level: 127, Voice: loud}
		if loud {
			a.Level = 10
		}
		b, _ := a.Marshal()
		_ = pkt.SetExtension(level, b)
	}
	return c.track.WriteRTP(pkt)
}

// Talk sends a packet every 20 ms, loud or not, until Close.
func (c *Client) Talk(loud bool) {
	go func() {
		tick := time.NewTicker(20 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-c.stop:
				return
			case <-tick.C:
				_ = c.Send(loud)
			}
		}
	}()
}

// HeardFrom is how many packets came in the stream of user.
func (c *Client) HeardFrom(user string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.heard[user]
}

// Close hangs up.
func (c *Client) Close() error {
	select {
	case <-c.stop:
	default:
		close(c.stop)
	}
	return c.PC.Close()
}
