package main

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
	"github.com/kipit-labs/kipitchat/internal/domain"
)

// endedWith is the code k's call ended with.
func (k *caller) endedWith(t *testing.T) string {
	t.Helper()
	var d struct{ Code string }
	if err := json.Unmarshal(k.until(t, ws.VoiceEnd).D, &d); err != nil {
		t.Fatal(err)
	}
	return d.Code
}

// Ana calls Bo from their conversation: it rings Bo on every tab and pushes; Bo declines, then answers the next one and
// they hear each other, no one else in it; parting ends it.
func TestJourneyDirectCall(t *testing.T) {
	t.Parallel()
	kid := clienttest.NewKipitid(t, "kipitchat", oidcSecret)
	withKipitid := withOIDC(kid.Provider, false)
	w := connectTo(t, kid, newTestAppWith(t, func(c *config.Config) { withKipitid(c); c.PublicIP = "127.0.0.1" }))
	ana, bo, cy := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo"), w.signIn("sub-cy", "Cy")
	if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.pull()
	anaID, boID := me(t, ana).ID, me(t, bo).ID
	var d domain.Direct
	want(t, "open", ana.do("PUT", "/api/directs/"+boID, nil, &d), http.StatusOK)
	phone := "https://web.push.apple.com/bo"
	subscribe(t, bo, phone)
	in := func(c *client) (ps []domain.Participant) {
		t.Helper()
		want(t, "who is in", c.do("GET", "/api/directs/voice", nil, &ps), http.StatusOK)
		return ps
	}

	tab := bo.socket()
	k := call(t, ana, d.ChannelID)
	var p domain.Participant
	if tab.expect(ws.VoiceState, &p); p.UserID != anaID || !p.Ringing || p.ChannelID != d.ChannelID || p.CommunityID != "" || p.AvatarID != "sub-ana" {
		t.Errorf("bo is told %+v", p)
	}
	if ps := in(bo); len(ps) != 1 || !ps[0].Ringing {
		t.Errorf("in the call: %+v", ps)
	}
	if got := w.app.sentPushes(); len(got) != 1 || got[0].endpoint != phone || got[0].Title != "Ana" || got[0].Body != "Is calling you" || got[0].URL != "/d/"+d.ChannelID {
		t.Errorf("pushed %+v", got)
	}
	tab.send(`{"t":"voice.decline","d":{"channel_id":"` + d.ChannelID + `"}}`)
	if code := k.endedWith(t); code != "voice_declined" {
		t.Errorf("declined: %s", code)
	}
	tab.expect(ws.VoiceLeft, nil)

	want(t, "silence", bo.do("PUT", "/api/channels/"+d.ChannelID+"/notify", map[string]string{"level": "none"}, nil), http.StatusNoContent)
	a := call(t, ana, d.ChannelID)
	a.until(t, ws.VoiceState)
	if got := w.app.sentPushes(); len(got) != 0 {
		t.Errorf("silenced, pushed %+v", got)
	}
	b := call(t, bo, d.ChannelID)
	a.Talk(true)
	b.heard(t, anaID, 20)
	if ps := in(ana); len(ps) != 2 || ps[0].Ringing || ps[1].Ringing {
		t.Errorf("answered: %+v", ps)
	}
	if ps := in(cy); len(ps) != 0 {
		t.Errorf("cy sees %+v", ps)
	}
	if code := call(t, cy, d.ChannelID).endedWith(t); code != "not_found" {
		t.Errorf("cy joins: %s", code)
	}

	want(t, "unfriend", bo.do("DELETE", "/api/social/friends/"+anaID, nil, nil), http.StatusNoContent)
	a.endedWith(t)
	b.endedWith(t)
	if code := call(t, ana, d.ChannelID).endedWith(t); code != "not_friends" {
		t.Errorf("ana calls bo, no friend: %s", code)
	}
}

// A call Bo doesn't take leaves a "Missed call" in the conversation, unread for Bo and pushed; one declined, or answered on
// another of Bo's devices, leaves nothing. The caller giving up doesn't read what Bo wrote meanwhile.
func TestJourneyMissedCall(t *testing.T) {
	t.Parallel()
	kid := clienttest.NewKipitid(t, "kipitchat", oidcSecret)
	withKipitid := withOIDC(kid.Provider, false)
	w := connectTo(t, kid, newTestAppWith(t, func(c *config.Config) { withKipitid(c); c.PublicIP = "127.0.0.1" }))
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.pull()
	anaID, boID := me(t, ana).ID, me(t, bo).ID
	var d domain.Direct
	want(t, "open", ana.do("PUT", "/api/directs/"+boID, nil, &d), http.StatusOK)
	subscribe(t, bo, "https://web.push.apple.com/bo")
	path := "/api/channels/" + d.ChannelID + "/messages"
	// lines are how many missed calls, and unread messages, Bo has in the conversation.
	lines := func() (missed, count int) {
		t.Helper()
		var ms []domain.Message
		want(t, "history", bo.do("GET", path, nil, &ms), http.StatusOK)
		for _, m := range ms {
			if m.MissedCall {
				missed++
			}
		}
		u, _ := unreadIn(t, bo, d.ChannelID)
		return missed, u.Mentions
	}
	ring := func(tab *socket) *caller {
		t.Helper()
		k := call(t, ana, d.ChannelID)
		tab.expect(ws.VoiceState, nil)
		return k
	}
	told := func(tab *socket) {
		t.Helper()
		var m domain.Message
		if tab.expect(ws.MessageNew, &m); !m.MissedCall || m.AuthorID != anaID || m.AuthorName != "Ana" || m.ChannelID != d.ChannelID || m.CommunityID != "" {
			t.Errorf("bo is told %+v", m)
		}
	}

	// Hung up, then the connection lost: two calls, two lines.
	tab := bo.socket()
	k := ring(tab)
	k.s.send(`{"t":"voice.leave","d":{}}`)
	tab.expect(ws.VoiceLeft, nil)
	told(tab)
	if got := w.app.sentPushes(); len(got) != 2 || got[1].Title != "Ana" || got[1].Body != "Missed call" || got[1].URL != "/d/"+d.ChannelID || got[1].Tag != got[0].Tag {
		t.Errorf("pushed %+v", got)
	}
	k = ring(tab)
	want(t, "bo writes", bo.do("POST", path, map[string]string{"nonce": "n1", "body": "in a meeting"}, nil), http.StatusCreated)
	tab.expect(ws.MessageNew, nil)
	_ = k.s.c.CloseNow()
	tab.expect(ws.VoiceLeft, nil)
	told(tab)
	if missed, count := lines(); missed != 2 || count != 1 {
		t.Errorf("%d missed calls, %d unread since bo wrote", missed, count)
	}
	if u, _ := unreadIn(t, ana, d.ChannelID); !u.Unread || u.Mentions != 1 {
		t.Errorf("what bo wrote, for ana: %+v", u)
	}

	// Declined, then answered on another device.
	k = ring(tab)
	tab.send(`{"t":"voice.decline","d":{"channel_id":"` + d.ChannelID + `"}}`)
	k.endedWith(t)
	tab.expect(ws.VoiceLeft, nil)
	k = ring(tab)
	b := call(t, bo, d.ChannelID)
	k.Talk(true)
	b.heard(t, anaID, 5)
	k.s.send(`{"t":"voice.leave","d":{}}`)
	b.until(t, ws.VoiceLeft)

	// Friends no more while it rings.
	b.s.send(`{"t":"voice.leave","d":{}}`)
	b.until(t, ws.VoiceLeft)
	k = call(t, ana, d.ChannelID)
	k.until(t, ws.VoiceState)
	want(t, "unfriend", bo.do("DELETE", "/api/social/friends/"+anaID, nil, nil), http.StatusNoContent)
	k.endedWith(t)
	if missed, _ := lines(); missed != 2 {
		t.Errorf("%d missed calls after one declined, one answered and one cut, want the 2 before", missed)
	}
}
