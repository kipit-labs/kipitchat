package main

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sfu/sfutest"
)

// caller is a browser in a voice call: its socket signals a pion client, which answers each offer as it comes.
type caller struct {
	*sfutest.Client
	s  *socket
	id string
	// frames are the socket's other frames; closed gets its close status once it closes.
	frames chan frame
	closed chan websocket.StatusCode
	// screens are the ends of the screens it shares and watches, by number (journey_screens_test.go).
	screens sync.Map
}

// voiceApp is an app whose voice port announces 127.0.0.1, as KIPITCHAT_PUBLIC_IP would a public address.
func voiceApp(t *testing.T) *testApp {
	return newTestAppWith(t, func(c *config.Config) { c.PublicIP = "127.0.0.1" })
}

// call has c join the voice channel on a new socket.
func call(t *testing.T, c *client, channel string) *caller {
	t.Helper()
	pc, err := sfutest.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	k := &caller{Client: pc, s: c.socket(), id: userID(t, c), frames: make(chan frame, 256), closed: make(chan websocket.StatusCode, 1)}
	go k.signal(t)
	k.s.send(`{"t":"voice.join","d":{"channel_id":"` + channel + `"}}`)
	return k
}

// signal answers the offers on k's socket, and passes on its other frames, until it closes.
func (k *caller) signal(t *testing.T) {
	for {
		_, b, err := k.s.c.Read(t.Context())
		if err != nil {
			k.closed <- websocket.CloseStatus(err)
			return
		}
		var f frame
		_ = json.Unmarshal(b, &f)
		var d struct {
			N   int
			SDP string
		}
		_ = json.Unmarshal(f.D, &d)
		typ, answer := ws.VoiceAnswer, k.Answer
		if sc, ok := k.screens.Load(d.N); ok && f.T == ws.ScreenOffer {
			typ, answer = ws.ScreenAnswer, sc.(*sfutest.Screen).Answer
		} else if f.T != ws.VoiceOffer {
			k.frames <- f
			continue
		}
		a, err := answer(d.SDP)
		if err != nil {
			continue // the client hung up: the tests check what it heard
		}
		raw, _ := json.Marshal(map[string]any{"t": typ, "d": map[string]any{"n": d.N, "sdp": a}})
		_ = k.s.c.Write(t.Context(), websocket.MessageText, raw)
	}
}

// until is k's next frame of type t, the others skipped.
func (k *caller) until(t *testing.T, typ string) frame {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case f := <-k.frames:
			if f.T == typ {
				return f
			}
		case <-deadline:
			t.Fatalf("no %s frame", typ)
		}
	}
}

// closedWith is the status k's socket was closed with.
func (k *caller) closedWith(t *testing.T) websocket.StatusCode {
	t.Helper()
	select {
	case code := <-k.closed:
		return code
	case <-time.After(10 * time.Second):
		t.Fatal("still open")
	}
	return 0
}

// heard waits until k heard n packets from user.
func (k *caller) heard(t *testing.T, user string, n int) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for k.HeardFrom(user) < n {
		select {
		case <-k.Heard:
		case <-deadline:
			t.Fatalf("heard %d packets from %s", k.HeardFrom(user), user)
		}
	}
}

// voiceChannel has the owner c add a voice channel to the community.
func voiceChannel(t *testing.T, c *client, community string) string {
	t.Helper()
	var ch struct{ ID string }
	want(t, "voice channel", c.do("POST", "/api/channels", map[string]string{"community_id": community, "kind": "voice", "name": "Lounge"},
		&ch), http.StatusCreated)
	return ch.ID
}

type participant struct {
	ChannelID string `json:"channel_id"`
	UserID    string `json:"user_id"`
	Name      string
	Muted     bool
	Deafened  bool
	Talking   bool
	Sharing   bool
}

// Two people join a voice channel and hear each other through the real SFU; members see who is in it and who talks;
// outsiders see nothing of it and can't join it.
func TestJourneyVoice(t *testing.T) {
	t.Parallel()
	app := voiceApp(t)
	adm := app.setUp(t)
	ana, bo, cy := app.join(t, adm, "ana@kipitchat.test", "Ana"), app.join(t, adm, "bo@kipitchat.test", "Bo"),
		app.join(t, adm, "cy@kipitchat.test", "Cy")
	var club, other community
	want(t, "club", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &club), http.StatusCreated)
	want(t, "other", cy.do("POST", "/api/communities", map[string]string{"name": "Other"}, &other), http.StatusCreated)
	joins(t, bo, newInvite(t, ana, club.ID, map[string]int{}).Code)
	lounge, elsewhere := voiceChannel(t, ana, club.ID), voiceChannel(t, cy, other.ID)
	if r := ana.do("GET", "/api/health", nil, nil); r.header.Get("Permissions-Policy") != "camera=(), microphone=(self), geolocation=()" {
		t.Errorf("Permissions-Policy %q", r.header.Get("Permissions-Policy"))
	}

	watcher := bo.socket() // Bo's other tab, not in the call
	a := call(t, ana, lounge)
	a.until(t, ws.VoiceState) // in before Bo: the list below is in the order they joined
	b := call(t, bo, lounge)
	a.Talk(true)
	b.Talk(false)
	b.heard(t, a.id, 20)
	a.heard(t, b.id, 20)
	var p participant
	for {
		f := watcher.next()
		if f.T == ws.VoiceState {
			_ = json.Unmarshal(f.D, &p)
			if p.UserID == a.id && p.Talking {
				break
			}
		}
	}
	var in []participant
	want(t, "who is in voice", bo.do("GET", "/api/communities/"+club.ID+"/voice", nil, &in), http.StatusOK)
	if len(in) != 2 || in[0].UserID != a.id || in[0].Name != "Ana" || in[0].ChannelID != lounge || in[1].UserID != b.id {
		t.Errorf("participants %+v", in)
	}
	want(t, "an outsider asks", cy.do("GET", "/api/communities/"+club.ID+"/voice", nil, nil), http.StatusNotFound, "not_found")

	// Cy can't join another community's channel, nor a text one, nor send for Ana's call.
	cs := cy.socket()
	for _, ch := range []string{lounge, general(t, cy, other.ID)} {
		cs.send(`{"t":"voice.join","d":{"channel_id":"` + ch + `"}}`)
		var e map[string]string
		cs.expect(ws.VoiceEnd, &e)
		if e["code"] != "not_found" {
			t.Errorf("cy joining %s: %v", ch, e)
		}
	}
	cs.send(`{"t":"voice.mute","d":{"muted":true}}`)
	cs.expect(ws.Error, nil)
	// Cy's own channel, joined, holds only Cy: Ana's audio doesn't reach another community's call.
	cy1 := call(t, cy, elsewhere)
	cy1.Talk(true)
	b.heard(t, a.id, b.HeardFrom(a.id)+25)
	if cy1.HeardFrom(a.id) != 0 || a.HeardFrom(cy1.id) != 0 {
		t.Error("two calls heard each other")
	}

	// Muted, Ana is heard no more.
	a.s.send(`{"t":"voice.mute","d":{"muted":true}}`)
	for {
		f := watcher.next()
		if f.T == ws.VoiceState {
			_ = json.Unmarshal(f.D, &p)
			if p.UserID == a.id && p.Muted {
				break
			}
		}
	}
	b.Talk(true)
	a.heard(t, b.id, a.HeardFrom(b.id)+10) // what was on its way
	before := b.HeardFrom(a.id)
	a.heard(t, b.id, a.HeardFrom(b.id)+25)
	if got := b.HeardFrom(a.id); got != before {
		t.Errorf("Bo heard %d packets of Ana muted", got-before)
	}

	// Leaving: the others are told.
	a.s.send(`{"t":"voice.leave","d":{}}`)
	var left map[string]string
	for {
		f := watcher.next()
		if f.T == ws.VoiceLeft {
			_ = json.Unmarshal(f.D, &left)
			break
		}
	}
	if left["user_id"] != a.id || left["channel_id"] != lounge || left["community_id"] != club.ID {
		t.Errorf("left %v", left)
	}
}

// Losing access drops someone from the SFU at once, both ways: a kick, a ban, leaving, a sign-out everywhere, an
// account deleted.
func TestJourneyVoiceDrops(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		// lose has Bo lose access; code is what his call's socket hears, "" when it closes instead.
		lose func(t *testing.T, ana, bo, adm *client, club, boID string)
		code string
	}{
		{"kick", func(t *testing.T, ana, _, _ *client, club, boID string) {
			want(t, "kick", ana.do("DELETE", "/api/communities/"+club+"/members/"+boID, nil, nil), http.StatusNoContent)
		}, "not_found"},
		{"ban", func(t *testing.T, ana, _, _ *client, club, boID string) {
			want(t, "ban", ana.do("PUT", "/api/communities/"+club+"/bans/"+boID, map[string]string{}, nil), http.StatusNoContent)
		}, "not_found"},
		{"leave", func(t *testing.T, _, bo, _ *client, club, boID string) {
			want(t, "leave", bo.do("DELETE", "/api/communities/"+club+"/members/"+boID, nil, nil), http.StatusNoContent)
		}, "not_found"},
		{"account deleted", func(t *testing.T, _, bo, _ *client, _, _ string) {
			want(t, "delete", bo.do("DELETE", "/api/me", map[string]string{"password": password}, nil), http.StatusNoContent)
		}, ""},
		{"signed out everywhere", func(t *testing.T, _, _, adm *client, _, boID string) {
			want(t, "sign out", adm.do("DELETE", "/api/admin/users/"+boID+"/sessions", nil, nil), http.StatusNoContent)
		}, ""},
		{"signed out of this browser by another", func(t *testing.T, _, bo, _ *client, _, _ string) {
			jar, _ := cookiejar.New(nil)
			other := &client{t: t, base: bo.base, http: &http.Client{Jar: jar}}
			var list []signedIn
			want(t, "another browser", other.do("POST", "/api/auth/login", map[string]string{"email": "bo@kipitchat.test", "password": password},
				nil), http.StatusOK)
			want(t, "sessions", other.do("GET", "/api/me/sessions", nil, &list), http.StatusOK)
			i := slices.IndexFunc(list, func(s signedIn) bool { return !s.Current })
			want(t, "sign out", other.do("DELETE", "/api/me/sessions/"+list[i].ID, nil, nil), http.StatusNoContent)
		}, ""},
		{"signed out", func(t *testing.T, _, bo, _ *client, _, _ string) {
			want(t, "sign out", bo.do("POST", "/api/auth/logout", nil, nil), http.StatusNoContent)
		}, ""},
		{"account deleted by an admin", func(t *testing.T, _, _, adm *client, _, boID string) {
			want(t, "delete", adm.do("DELETE", "/api/admin/users/"+boID, nil, nil), http.StatusNoContent)
		}, ""},
		{"admin ban", func(t *testing.T, _, _, adm *client, _, boID string) {
			want(t, "ban", adm.do("PUT", "/api/admin/users/"+boID+"/ban", map[string]string{"reason": "spam"}, nil), http.StatusNoContent)
		}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := voiceApp(t)
			adm := app.setUp(t)
			ana, bo, cy := app.join(t, adm, "ana@kipitchat.test", "Ana"), app.join(t, adm, "bo@kipitchat.test", "Bo"),
				app.join(t, adm, "cy@kipitchat.test", "Cy")
			var club community
			want(t, "club", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &club), http.StatusCreated)
			joins(t, bo, newInvite(t, ana, club.ID, map[string]int{}).Code)
			joins(t, cy, newInvite(t, ana, club.ID, map[string]int{}).Code)
			lounge := voiceChannel(t, ana, club.ID)
			a, b, c := call(t, ana, lounge), call(t, bo, lounge), call(t, cy, lounge)
			for _, k := range []*caller{a, b, c} {
				k.Talk(true)
			}
			b.heard(t, a.id, 10)
			a.heard(t, b.id, 10)
			a.heard(t, c.id, 10)

			tc.lose(t, ana, bo, adm, club.ID, b.id)
			if tc.code != "" {
				var e map[string]string
				_ = json.Unmarshal(b.until(t, ws.VoiceEnd).D, &e)
				if e["code"] != tc.code {
					t.Errorf("end %v", e)
				}
			} else if code := b.closedWith(t); code != ws.StatusSignedOut {
				t.Errorf("closed with %v", code)
			}
			var left map[string]string
			_ = json.Unmarshal(a.until(t, ws.VoiceLeft).D, &left)
			if left["user_id"] != b.id {
				t.Errorf("left %v", left)
			}
			// Cy, still in the call, is the clock: while Ana hears 25 of Cy's packets, Bo and Ana hear nothing of each
			// other.
			a.heard(t, c.id, a.HeardFrom(c.id)+5) // what was on its way
			aBefore, bBefore := b.HeardFrom(a.id), a.HeardFrom(b.id)
			a.heard(t, c.id, a.HeardFrom(c.id)+25)
			if b.HeardFrom(a.id) != aBefore || a.HeardFrom(b.id) != bBefore {
				t.Errorf("after losing access, Bo heard %d of Ana's packets and Ana %d of his", b.HeardFrom(a.id)-aBefore,
					a.HeardFrom(b.id)-bBefore)
			}
		})
	}
}

// A voice channel deleted, or its community, ends the calls in it.
func TestJourneyVoiceChannelDeleted(t *testing.T) {
	t.Parallel()
	app := voiceApp(t)
	adm := app.setUp(t)
	ana, bo := app.join(t, adm, "ana@kipitchat.test", "Ana"), app.join(t, adm, "bo@kipitchat.test", "Bo")
	var club community
	want(t, "club", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &club), http.StatusCreated)
	joins(t, bo, newInvite(t, ana, club.ID, map[string]int{}).Code)
	lounge, other := voiceChannel(t, ana, club.ID), voiceChannel(t, ana, club.ID)
	a, b := call(t, ana, lounge), call(t, bo, other)
	a.until(t, ws.VoiceState)
	b.until(t, ws.VoiceState)
	want(t, "delete the lounge", ana.do("DELETE", "/api/channels/"+lounge, nil, nil), http.StatusNoContent)
	var e map[string]string
	if _ = json.Unmarshal(a.until(t, ws.VoiceEnd).D, &e); e["code"] != "not_found" {
		t.Errorf("end %v", e)
	}
	var in []participant
	want(t, "who is in voice", bo.do("GET", "/api/communities/"+club.ID+"/voice", nil, &in), http.StatusOK)
	if len(in) != 1 || in[0].UserID != b.id {
		t.Errorf("after the lounge went: %+v", in)
	}
	want(t, "delete the club", ana.do("DELETE", "/api/communities/"+club.ID, nil, nil), http.StatusNoContent)
	if _ = json.Unmarshal(b.until(t, ws.VoiceEnd).D, &e); e["code"] != "not_found" {
		t.Errorf("end %v", e)
	}
}
