package main

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sfu/sfutest"
)

// open readies k's end of its screen n, 1 the one it shares and 2 the one it watches, which signal answers for.
func (k *caller) open(t *testing.T, n int) *sfutest.Screen {
	t.Helper()
	sc, err := sfutest.NewScreen(n == 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sc.Close() })
	k.screens.Store(n, sc)
	return sc
}

// share has k share its screen, playing, and waits until it does: another's frame could overtake its own.
func (k *caller) share(t *testing.T) *sfutest.Screen {
	t.Helper()
	sc := k.open(t, 1)
	k.s.send(`{"t":"screen.share","d":{"n":1}}`)
	sc.Play(500)
	for p := (participant{}); !p.Sharing || p.UserID != k.id; {
		_ = json.Unmarshal(k.until(t, ws.VoiceState).D, &p)
	}
	return sc
}

// watch has k watch the screen of user.
func (k *caller) watch(t *testing.T, user string) *sfutest.Screen {
	t.Helper()
	sc := k.open(t, 2)
	k.s.send(`{"t":"screen.watch","d":{"n":2,"user_id":"` + user + `"}}`)
	return sc
}

// refused is the code of k's next screen.end.
func (k *caller) refused(t *testing.T) string {
	t.Helper()
	var e struct{ Code string }
	_ = json.Unmarshal(k.until(t, ws.ScreenEnd).D, &e)
	return e.Code
}

// sees waits until sc got n more packets.
func sees(t *testing.T, sc *sfutest.Screen, n int) {
	t.Helper()
	from, _ := sc.Seen()
	deadline := time.Now().Add(10 * time.Second)
	for got := from; got < from+n; got, _ = sc.Seen() {
		if time.Now().After(deadline) {
			t.Fatalf("got %d packets of the screen", got-from)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// screenRoom is a community of Ana's with Bo, Cy and Eve, all in its voice channel, and Dee outside. One screen may be
// shared at once.
func screenRoom(t *testing.T) (club community, people map[string]*client, in map[string]*caller) {
	t.Helper()
	app := newTestAppWith(t, func(c *config.Config) { c.PublicIP, c.MaxScreens, c.ScreenKbps = "127.0.0.1", 1, 1000 })
	adm := app.setUp(t)
	people, in = map[string]*client{}, map[string]*caller{}
	for _, name := range []string{"Ana", "Bo", "Cy", "Dee", "Eve"} {
		people[name] = app.join(t, adm, name+"@kipitchat.test", name)
	}
	want(t, "club", people["Ana"].do("POST", "/api/communities", map[string]string{"name": "Club"}, &club), http.StatusCreated)
	lounge := voiceChannel(t, people["Ana"], club.ID)
	for _, name := range []string{"Ana", "Bo", "Cy", "Eve"} {
		if name != "Ana" {
			joins(t, people[name], newInvite(t, people["Ana"], club.ID, map[string]int{}).Code)
		}
		in[name] = call(t, people[name], lounge)
		in[name].Talk(true)
	}
	in["Bo"].heard(t, in["Ana"].id, 5)
	in["Ana"].heard(t, in["Cy"].id, 5)
	return club, people, in
}

// Ana shares her screen: who is in the call sees she does, and only who chooses to watch is sent it. Someone outside the
// call, or the community, can't.
func TestJourneyScreen(t *testing.T) {
	t.Parallel()
	club, people, in := screenRoom(t)
	ana, bo, cy := in["Ana"], in["Bo"], in["Cy"]
	var state struct{ Screens bool }
	if want(t, "state", people["Bo"].do("GET", "/api/auth/state", nil, &state), http.StatusOK); !state.Screens {
		t.Error("the app isn't told screens may be shared")
	}
	ana.share(t)
	for p := (participant{}); !p.Sharing; {
		_ = json.Unmarshal(bo.until(t, ws.VoiceState).D, &p)
	}
	var list []participant
	want(t, "who shares", people["Cy"].do("GET", "/api/communities/"+club.ID+"/voice", nil, &list), http.StatusOK)
	if len(list) != 4 || !list[0].Sharing || list[1].Sharing {
		t.Errorf("in voice %+v", list)
	}
	sees(t, bo.watch(t, ana.id), 30)
	unasked := cy.open(t, 2) // Cy watches nothing: nothing is offered
	bo.heard(t, ana.id, bo.HeardFrom(ana.id)+10)
	if n, _ := unasked.Seen(); n != 0 {
		t.Errorf("Cy, not watching, got %d packets", n)
	}
	cy.s.send(`{"t":"screen.share","d":{"n":1}}`)
	if code := cy.refused(t); code != "screens_full" {
		t.Errorf("a second screen: %q", code)
	}

	// Dee, of no community here, and Cy once out of the call, watch nothing.
	want(t, "Dee's own", people["Dee"].do("POST", "/api/communities", map[string]string{"name": "Other"}, &club), http.StatusCreated)
	dee := call(t, people["Dee"], voiceChannel(t, people["Dee"], club.ID))
	cy.s.send(`{"t":"voice.leave","d":{}}`)
	for who, k := range map[string]*caller{"Dee": dee, "Cy": cy} {
		sc := k.watch(t, ana.id)
		if code := k.refused(t); code != "not_found" {
			t.Errorf("%s watching: %q", who, code)
		}
		if n, _ := sc.Seen(); n != 0 {
			t.Errorf("%s got %d packets", who, n)
		}
	}

	ana.s.send(`{"t":"screen.stop","d":{"n":1}}`)
	if code := bo.refused(t); code != "" {
		t.Errorf("the screen stopped: %q", code)
	}
	ana.heard(t, bo.id, ana.HeardFrom(bo.id)+10) // the voices go on
}

// A kick or a ban ends the screen at once: the watcher's own, and the sharer's for all.
func TestJourneyScreenDrops(t *testing.T) {
	t.Parallel()
	club, people, in := screenRoom(t)
	ana, bo, cy := in["Ana"], in["Bo"], in["Cy"]
	bo.share(t)
	a, c := ana.watch(t, bo.id), cy.watch(t, bo.id)
	sees(t, a, 20)
	sees(t, c, 20)
	// still fails if sc gets a packet while Ana hears 25 of Eve's, once those on their way came.
	still := func(what string, sc *sfutest.Screen) {
		t.Helper()
		eve := in["Eve"].id
		ana.heard(t, eve, ana.HeardFrom(eve)+5)
		before, _ := sc.Seen()
		ana.heard(t, eve, ana.HeardFrom(eve)+25)
		if n, _ := sc.Seen(); n != before {
			t.Errorf("%s: %d packets more", what, n-before)
		}
	}
	want(t, "kick Cy", people["Ana"].do("DELETE", "/api/communities/"+club.ID+"/members/"+cy.id, nil, nil), http.StatusNoContent)
	cy.until(t, ws.VoiceEnd)
	still("Cy, kicked", c)
	sees(t, a, 20)
	want(t, "ban Bo", people["Ana"].do("PUT", "/api/communities/"+club.ID+"/bans/"+bo.id, map[string]string{}, nil), http.StatusNoContent)
	if code := ana.refused(t); code != "" {
		t.Errorf("Bo's screen ended with %q", code)
	}
	still("Bo, banned", a)
}
