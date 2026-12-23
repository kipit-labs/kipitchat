package ws

import (
	"context"
	"encoding/json"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/voice"
)

const (
	// answerLimit is the biggest voice answer a client may send: a browser's SDP for 25 people is about 15 KiB.
	answerLimit = 32 << 10
	// voicePerSecond is how many voice frames a socket may send in a second; past it they're dropped.
	voicePerSecond = 50
)

// voice takes a voice frame for the socket's own call: no frame names a peer, so a socket can't reach another's.
// Past voicePerSecond in a second, frames but leave are dropped.
func (c *conn) voice(ctx context.Context, t string, raw json.RawMessage) {
	if time.Since(c.voiced) >= time.Second {
		c.voiced, c.voices = time.Now(), 0
	}
	if c.voices++; c.voices > voicePerSecond && t != VoiceLeave {
		return
	}
	v := c.h.o.Voice
	var err error
	switch t {
	case VoiceJoin:
		var d struct {
			ChannelID string `json:"channel_id"`
		}
		if err = decode(raw, &d); err == nil && len(d.ChannelID) > maxID {
			err = errInvalidFrame
		}
		if err == nil {
			name, picture, ok := c.checkSession(ctx) // a session that ended joins nothing
			if !ok {
				return
			}
			ended := func(err error) { c.send(encode(VoiceEnd, c.coded(err))) }
			// A join refused ends the call it would have been, so the client knows which frame failed; and the one it was
			// moving from, which the client lets go of then.
			if err := v.Join(ctx, voice.Client{ID: c.id, User: c.user, Name: name, Picture: picture,
				Offer: func(sdp string) { c.send(encode(VoiceOffer, map[string]string{"sdp": sdp})) },
				Ended: ended,
			}, d.ChannelID); err != nil {
				v.Leave(c.id)
				ended(err)
			}
		}
	case VoiceAnswer:
		var d struct{ SDP string }
		if err = decode(raw, &d); err == nil {
			err = v.Answer(c.id, d.SDP)
		}
	case VoiceCandidate:
		var d domain.ICECandidate
		if err = decode(raw, &d); err == nil {
			err = v.Candidate(c.id, d)
		}
	case VoiceMute:
		var d struct{ Muted, Deafened bool }
		if err = decode(raw, &d); err == nil {
			err = v.Mute(c.id, d.Muted, d.Deafened)
		}
	case VoiceLeave:
		v.Leave(c.id)
	case VoiceDecline:
		var d struct {
			ChannelID string `json:"channel_id"`
		}
		if err = decode(raw, &d); err == nil {
			err = v.Decline(ctx, c.user, d.ChannelID)
		}
	default:
		err = errInvalidFrame
	}
	if err != nil {
		c.fail(err)
	}
}

// decode reads a frame's data into v: errInvalidFrame when it doesn't fit.
func decode(raw json.RawMessage, v any) error {
	if json.Unmarshal(raw, v) != nil {
		return errInvalidFrame
	}
	return nil
}
