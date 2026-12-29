package main

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
)

const pushKey, pushAuth = "BHfIbkedHn47s1CV319c69Z74GWJ-uuIGSAxJVysVVsf2hv4TlAxw9YDqGaPmOHyOgf7GFxR0ZuagoyIKJgAmL0", "AAECAwQFBgcICQoLDA0ODw"

func subscribe(t *testing.T, c *client, endpoint string) {
	t.Helper()
	want(t, "subscribe "+endpoint, c.do("PUT", "/api/push/subscription", map[string]any{
		"name": "Phone", "endpoint": endpoint, "keys": map[string]string{"p256dh": pushKey, "auth": pushAuth},
	}, nil), http.StatusNoContent)
}

type devices struct {
	PublicKey string `json:"public_key"`
	Devices   []struct{ Name, Endpoint string }
}

// titles are the pushes sent since the last call, as "endpoint title".
func (a *testApp) titles() []string {
	var out []string
	for _, p := range a.sentPushes() {
		out = append(out, p.endpoint+" "+p.Title)
	}
	return out
}

// Pushes follow notify levels, in the recipient's language: a mention by default, every message at "all", nothing at
// "none", a channel's level over the community's; never to the author, nor while a tab of theirs shows the channel.
// A browser gone from its push service is forgotten; signing out stops a browser's pushes; one's devices are one's own.
func TestJourneyPush(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	base := "/api/channels/" + gen
	want(t, "French", p.member.do("PATCH", "/api/me", map[string]string{"language": "fr"}, nil), http.StatusOK)
	var d devices
	want(t, "the key", p.member.do("GET", "/api/push", nil, &d), http.StatusOK)
	if d.PublicKey != "BPublicKey" || d.Devices == nil {
		t.Fatalf("devices = %+v", d)
	}
	want(t, "an unknown push service", p.member.do("PUT", "/api/push/subscription", map[string]any{"endpoint": "https://evil.example/x",
		"keys": map[string]string{"p256dh": pushKey, "auth": pushAuth}}, nil), http.StatusBadRequest, "push_endpoint_invalid")
	phone := "https://web.push.apple.com/member"
	subscribe(t, p.member, phone)
	subscribe(t, p.owner, "https://fcm.googleapis.com/owner")

	say(t, p.owner, gen, "hello @Member", "")
	if got := p.app.titles(); !slices.Equal(got, []string{phone + " Owner dans #general · Club"}) {
		t.Fatalf("a mention: %v", got)
	}
	say(t, p.admin, gen, "no one", "") // each sends at most 5 messages in 5 seconds
	say(t, p.member, gen, "mine, @Member", "")
	if got := p.app.titles(); len(got) != 0 {
		t.Errorf("no mention, and one's own: %v", got)
	}

	tab := p.member.socket()
	tab.send(`{"t":"focus","d":{"channel_id":"` + gen + `"}}`)
	tab.send(`{"t":"nope"}`) // answered once the focus is taken
	tab.expect(ws.Error, nil)
	say(t, p.owner, gen, "watching, @Member?", "")
	tab.expect(ws.MessageNew, nil)
	tab.expect(ws.Mention, nil)
	if got := p.app.titles(); len(got) != 0 {
		t.Errorf("while a tab shows the channel: %v", got)
	}
	tab.send(`{"t":"focus","d":{"channel_id":""}}`)
	tab.send(`{"t":"nope"}`)
	tab.expect(ws.Error, nil)

	level := func(path, l string) {
		t.Helper()
		want(t, path+" "+l, p.member.do("PUT", path+"/notify", map[string]string{"level": l}, nil), http.StatusNoContent)
	}
	// Each push reads the level as it goes: it is waited for before the level changes.
	var got []string
	level(base, "all")
	say(t, p.owner, gen, "plain", "")
	got = append(got, p.app.titles()...)
	level(base, "none")
	say(t, p.admin, gen, "@Member muted", "")
	got = append(got, p.app.titles()...)
	level(base, "")
	level("/api/communities/"+p.id, "none")
	say(t, p.admin, gen, "@Member muted there", "")
	got = append(got, p.app.titles()...)
	level("/api/communities/"+p.id, "all")
	say(t, p.owner, gen, "all of it", "")
	got = append(got, p.app.titles()...)
	if !slices.Equal(got, []string{phone + " Owner dans #general · Club", phone + " Owner dans #general · Club"}) {
		t.Errorf("by levels: %v", got)
	}

	want(t, "someone else's device", p.owner.do("DELETE", "/api/push/subscription", map[string]string{"endpoint": phone}, nil),
		http.StatusNoContent)
	if want(t, "devices", p.member.do("GET", "/api/push", nil, &d), http.StatusOK); len(d.Devices) != 1 || d.Devices[0].Name != "Phone" {
		t.Errorf("after another's delete: %+v", d)
	}
	p.app.pushes.mu.Lock()
	p.app.pushes.gone[phone] = true
	p.app.pushes.mu.Unlock()
	say(t, p.admin, gen, "gone?", "")
	_ = p.app.titles()
	if want(t, "devices", p.member.do("GET", "/api/push", nil, &d), http.StatusOK); len(d.Devices) != 0 {
		t.Errorf("a gone browser kept: %+v", d)
	}

	// Signed in on a second browser, subscribed there, then signed out of it: no more pushes to it.
	laptop := "https://fcm.googleapis.com/member-laptop"
	other := p.app.client(t)
	want(t, "sign in", other.do("POST", "/api/auth/login", map[string]string{"email": "member@kipitchat.test", "password": password},
		nil), http.StatusOK)
	subscribe(t, other, laptop)
	say(t, p.admin, gen, "to the laptop", "")
	if got := p.app.titles(); !slices.Equal(got, []string{laptop + " Admin dans #general · Club"}) {
		t.Fatalf("the laptop: %v", got)
	}
	want(t, "sign out", other.do("POST", "/api/auth/logout", nil, nil), http.StatusNoContent)
	say(t, p.owner, gen, "signed out", "")
	subscribe(t, p.member, phone)
	want(t, "kick", p.owner.do("DELETE", "/api/communities/"+p.id+"/members/"+p.memberID, nil, nil), http.StatusNoContent)
	var random struct{ ID string }
	want(t, "channel", p.owner.do("POST", "/api/channels", map[string]string{"community_id": p.id, "kind": "text", "name": "random"},
		&random), http.StatusCreated)
	say(t, p.owner, random.ID, "@Member kicked", "")
	if got := p.app.titles(); len(got) != 0 {
		t.Errorf("signed out, then kicked: %v", got)
	}
}

// Signed out, then in again on the same browser: its subscription, bound to the old session, isn't listed (the
// switch doesn't read "on" for nothing) until the app, loading, subscribes it again; then a mention pushes to it.
func TestJourneyPushAfterSigningInAgain(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	laptop := "https://fcm.googleapis.com/member-laptop"
	other := p.app.client(t)
	login := func() {
		t.Helper()
		want(t, "sign in", other.do("POST", "/api/auth/login", map[string]string{"email": "member@kipitchat.test", "password": password},
			nil), http.StatusOK)
	}
	login()
	subscribe(t, other, laptop)
	want(t, "sign out", other.do("POST", "/api/auth/logout", nil, nil), http.StatusNoContent)
	login()
	var d devices
	if want(t, "devices", other.do("GET", "/api/push", nil, &d), http.StatusOK); len(d.Devices) != 0 {
		t.Errorf("a browser on an ended session is listed: %+v", d.Devices)
	}
	say(t, p.owner, gen, "hi @Member", "")
	if got := p.app.titles(); len(got) != 0 {
		t.Errorf("pushed to an ended session: %v", got)
	}
	subscribe(t, other, laptop) // what the app does on load, the permission granted
	say(t, p.owner, gen, "again @Member", "")
	if got := p.app.titles(); !slices.Equal(got, []string{laptop + " Owner in #general · Club"}) {
		t.Errorf("after subscribing again: %v", got)
	}
}

// A session unused past the idle limit is signed out: its browser gets no more pushes, nor shows among the devices.
func TestJourneyPushIdleSession(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	subscribe(t, p.member, "https://fcm.googleapis.com/member")
	ss, err := p.app.st.ListSessions(t.Context(), p.memberID)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range ss {
		if err := p.app.st.TouchSession(t.Context(), s.TokenHash, time.Now().Add(-accounts.IdleTTL-time.Hour), ""); err != nil {
			t.Fatal(err)
		}
	}
	say(t, p.owner, gen, "hi @Member", "")
	if got := p.app.titles(); len(got) != 0 {
		t.Errorf("pushed to an idle session: %v", got)
	}
	want(t, "the idle session", p.member.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
}
