package ws

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

const (
	// StatusSignedOut closes a socket whose session ended: the client signs in again rather than reconnect.
	StatusSignedOut websocket.StatusCode = 4001
	// writeTimeout bounds a write to a client.
	writeTimeout = 10 * time.Second
	// typingEvery is how often a socket's typing frames are passed on, at most.
	typingEvery = time.Second
	// focusPerSecond is how many focus frames a socket has taken in a second: a tab sends one as it shows or hides a
	// channel. Past it they're dropped, as each takes the hub's lock, everyone's.
	focusPerSecond = 10
	// maxID is the longest channel id a frame may name: a ULID fits.
	maxID = 64
)

// conn is one socket: a reader of the client's frames, and a writer of its events, which the hub queues in out.
type conn struct {
	h  *Hub
	ws *websocket.Conn
	// id names the socket to voice: a call belongs to the socket that joined it.
	id          string
	user, token string
	out         chan []byte
	// drop ends the socket without a word: Serve returns.
	drop  context.CancelFunc
	typed time.Time
	// focused is when the second of focus frames counted in focuses began.
	focused time.Time
	focuses int
	// voiced is when the second of voice frames counted in voices began.
	voiced  time.Time
	voices  int
	closing sync.Once
	// focus is the channel the tab shows while visible, "" for none: no push of it then. Guarded by the hub's mu.
	focus string
}

// Serve upgrades r to the socket of user, whose session token is token, and serves it until either side closes it.
// The upgrade checks the Origin is the app's own host. ErrTooManySockets, before upgrading, for a user who holds
// enough already.
func (h *Hub) Serve(w http.ResponseWriter, r *http.Request, user, token string) error {
	if h.full(user) {
		return ErrTooManySockets
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return nil // Accept answered: a cross-origin request, or not a WebSocket one
	}
	defer func() { _ = ws.CloseNow() }()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	c := &conn{h: h, ws: ws, id: ids.New(), user: user, token: token, out: make(chan []byte, h.o.Buffer), drop: cancel}
	if !h.add(c) { // another socket of theirs opened meanwhile
		_ = ws.Close(websocket.StatusTryAgainLater, ErrTooManySockets.Code)
		return nil
	}
	defer h.remove(c)
	limit := h.o.ReadLimit
	if h.o.Voice != nil {
		defer h.o.Voice.Leave(c.id) // a call ends with its socket
		limit = max(limit, answerLimit)
	}
	ws.SetReadLimit(limit)
	c.send(encode(Hello, map[string]string{"user_id": user}))
	go c.write(ctx)
	c.read(ctx)
	return nil
}

// send queues an event; a client that doesn't read fast enough to leave room is dropped at once, so the hub never
// waits.
func (c *conn) send(b []byte) {
	select {
	case c.out <- b:
	default:
		c.drop()
	}
}

// close closes the socket with code, without waiting for the client: Serve ends once the read fails.
func (c *conn) close(code websocket.StatusCode, reason string) {
	c.closing.Do(func() { go func() { _ = c.ws.Close(code, reason) }() })
}

func (c *conn) write(ctx context.Context) {
	defer c.drop()
	beat := time.NewTicker(c.h.o.Heartbeat)
	defer beat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case b := <-c.out:
			wctx, done := context.WithTimeout(ctx, writeTimeout)
			err := c.ws.Write(wctx, websocket.MessageText, b)
			done()
			if err != nil {
				return
			}
		case <-beat.C:
			pctx, done := context.WithTimeout(ctx, c.h.o.Heartbeat)
			err := c.ws.Ping(pctx)
			done()
			if err != nil {
				c.close(websocket.StatusGoingAway, "no heartbeat")
				return
			}
			c.checkSession(ctx)
		}
	}
}

// checkSession is the person's name, picture and avatar id, now, while the socket's session lasts; it closes the socket once the session
// ended. ok is false then, or when the session can't be told.
func (c *conn) checkSession(ctx context.Context) (name, picture, avatarID string, ok bool) {
	name, picture, avatarID, err := c.h.o.Authenticate(ctx, c.token)
	if domain.IsKind(err, domain.ErrUnauthorized) {
		c.close(StatusSignedOut, "signed out")
	} else if err != nil && ctx.Err() == nil {
		c.h.o.Log.Warn("hub: session check", "err", err)
	}
	return name, picture, avatarID, err == nil
}

func (c *conn) read(ctx context.Context) {
	for {
		typ, b, err := c.ws.Read(ctx) // a frame over the read limit closes the socket
		if err != nil {
			return
		}
		var f struct {
			T string
			D json.RawMessage
		}
		if typ != websocket.MessageText || json.Unmarshal(b, &f) != nil {
			c.fail(errInvalidFrame)
			continue
		}
		if int64(len(b)) > c.h.o.ReadLimit && f.T != VoiceAnswer && f.T != ScreenAnswer { // only an SDP answer may be bigger
			c.close(websocket.StatusMessageTooBig, "frame too big")
			continue // the read fails once the close is done
		}
		if (strings.HasPrefix(f.T, "voice.") || strings.HasPrefix(f.T, "screen.")) && c.h.o.Voice != nil {
			c.voice(ctx, f.T, f.D)
			continue
		}
		var d struct {
			ChannelID string `json:"channel_id"`
		}
		if f.T != Typing && f.T != Focus || json.Unmarshal(f.D, &d) != nil || len(d.ChannelID) > maxID {
			c.fail(errInvalidFrame)
			continue
		}
		if f.T == Focus {
			if time.Since(c.focused) >= time.Second {
				c.focused, c.focuses = time.Now(), 0
			}
			if c.focuses++; c.focuses <= focusPerSecond {
				c.h.focus(c, d.ChannelID)
			}
		} else {
			c.typing(ctx, d.ChannelID)
		}
	}
}

// typing tells the channel's others I'm typing there, if I may write in it, at most every typingEvery.
func (c *conn) typing(ctx context.Context, channelID string) {
	if time.Since(c.typed) < typingEvery {
		return
	}
	c.typed = time.Now()
	name, _, _, ok := c.checkSession(ctx) // a session that ended types nothing; a rename shows at once
	if !ok {
		return
	}
	ch, err := c.h.o.Typing(ctx, c.user, channelID)
	if err != nil {
		c.fail(err)
		return
	}
	c.h.Publish(ctx, channelID, Typing, map[string]string{"community_id": ch.CommunityID, "channel_id": channelID, "user_id": c.user,
		"name": name}, c.user)
}

// fail answers a frame with the error's code.
func (c *conn) fail(err error) { c.send(encode(Error, c.coded(err))) }

// codedError is an error as a frame carries it.
type codedError struct {
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

// coded is err's code and params; one the user can't act on is logged.
func (c *conn) coded(err error) codedError {
	d := codedError{Code: accountshttp.CodeInternal}
	var ce *domain.Error
	switch {
	case errors.As(err, &ce):
		d.Code, d.Params = ce.Code, ce.Params
	case domain.IsKind(err, domain.ErrNotFound):
		d.Code = accountshttp.CodeNotFound
	case domain.IsKind(err, domain.ErrInvalid):
		d.Code = errInvalidFrame.Code
	default:
		c.h.o.Log.Error("hub: frame", "err", err)
	}
	return d
}
