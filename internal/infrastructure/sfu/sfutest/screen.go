package sfutest

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

// Screen is the browser's end of a screen, one it shares or one it watches.
type Screen struct {
	PC *webrtc.PeerConnection
	// track is the video shared, nil for a screen watched.
	track *webrtc.TrackLocalStaticRTP
	added bool
	seq   atomic.Uint32
	stop  chan struct{}
	once  sync.Once
	// Asked is how many whole pictures a sharer was asked for.
	Asked atomic.Int32

	mu   sync.Mutex
	got  map[uint16]int
	last uint16
	ssrc uint32
}

// NewScreen is one its browser shares, or watches.
func NewScreen(shares bool, networks ...webrtc.NetworkType) (*Screen, error) {
	if len(networks) == 0 {
		networks = []webrtc.NetworkType{webrtc.NetworkTypeUDP4}
	}
	vp8 := webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8, ClockRate: 90000}
	m := &webrtc.MediaEngine{}
	if err := m.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: vp8, PayloadType: 96}, webrtc.RTPCodecTypeVideo); err != nil {
		return nil, err
	}
	pc, err := connection(m, networks)
	if err != nil {
		return nil, err
	}
	c := &Screen{PC: pc, stop: make(chan struct{}), got: map[uint16]int{}}
	if shares {
		if c.track, err = webrtc.NewTrackLocalStaticRTP(vp8, "screen", "me"); err != nil {
			return nil, err
		}
	}
	pc.OnTrack(func(t *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		for {
			p, _, err := t.ReadRTP()
			if err != nil {
				return
			}
			c.mu.Lock()
			c.got[p.SequenceNumber]++
			c.last, c.ssrc = p.SequenceNumber, p.SSRC
			c.mu.Unlock()
		}
	})
	return c, nil
}

// Answer answers the server's offer, sending the video of a screen shared.
func (c *Screen) Answer(offer string) (string, error) {
	if err := c.PC.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		return "", err
	}
	if c.track != nil && !c.added {
		c.added = true
		sender, err := c.PC.AddTrack(c.track)
		if err != nil {
			return "", err
		}
		go func() {
			for {
				pkts, _, err := sender.ReadRTCP()
				if err != nil {
					return
				}
				for _, p := range pkts {
					if _, ok := p.(*rtcp.PictureLossIndication); ok {
						c.Asked.Add(1)
					}
				}
			}
		}()
	}
	return answer(c.PC)
}

// Send sends one packet of size bytes.
func (c *Screen) Send(size int) error {
	n := c.seq.Add(1)
	return c.track.WriteRTP(&rtp.Packet{Header: rtp.Header{Version: 2, SequenceNumber: uint16(n), Timestamp: n * 333}, Payload: make([]byte, size)})
}

// Play sends kbps of video until Close.
func (c *Screen) Play(kbps int) {
	const size = 1150
	go func() {
		tick := time.NewTicker(time.Second * size * 8 / time.Duration(kbps*1000))
		defer tick.Stop()
		for {
			select {
			case <-c.stop:
				return
			case <-tick.C:
				_ = c.Send(size)
			}
		}
	}()
}

// Seen is how many different packets a watcher got, and the last one's number.
func (c *Screen) Seen() (n int, last uint16) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.got), c.last
}

// Times is how many times packet seq came.
func (c *Screen) Times(seq uint16) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.got[seq]
}

// Ask asks for packet seq again.
func (c *Screen) Ask(seq uint16) error {
	return c.PC.WriteRTCP([]rtcp.Packet{&rtcp.TransportLayerNack{MediaSSRC: c.video(), Nacks: []rtcp.NackPair{{PacketID: seq}}}})
}

// NeedPicture asks for a whole picture.
func (c *Screen) NeedPicture() error {
	return c.PC.WriteRTCP([]rtcp.Packet{&rtcp.PictureLossIndication{MediaSSRC: c.video()}})
}

// Report says that lost of 256 packets were.
func (c *Screen) Report(lost uint8) error {
	return c.PC.WriteRTCP([]rtcp.Packet{&rtcp.ReceiverReport{Reports: []rtcp.ReceptionReport{{SSRC: c.video(), FractionLost: lost}}}})
}

func (c *Screen) video() uint32 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ssrc
}

// Close closes it.
func (c *Screen) Close() error {
	c.once.Do(func() { close(c.stop) })
	return c.PC.Close()
}
