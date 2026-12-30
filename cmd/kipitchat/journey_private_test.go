package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
)

// privateChannel has the admin c make a private channel of the kind in the community.
func privateChannel(t *testing.T, c *client, community, kind string) string {
	t.Helper()
	var ch struct {
		ID      string
		Private bool
	}
	want(t, "private channel", c.do("POST", "/api/channels", map[string]any{"community_id": community, "kind": kind, "name": "den", "private": true},
		&ch), http.StatusCreated)
	if !ch.Private {
		t.Fatal("not private")
	}
	return ch.ID
}

// Every route that names a channel, for a private one: a member kept out is answered as an outsider is, not found, and
// nothing they read names it. Added, they are in it; taken out, or demoted, they are out at once.
func TestJourneyPrivateChannelAccess(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	den := privateChannel(t, p.admin, p.id, "text")
	base := "/api/channels/" + den
	var said pictureMessage
	want(t, "a picture", sendForm(t, p.owner, den, &said, "message", draft("n1", "secret plan"), "picture", string(pngFile(t, 4))), http.StatusCreated)
	msg := base + "/messages/" + said.ID
	var held fileMessage
	want(t, "a file", sendFile(t, p.owner, den, "plan.pdf", "secret", "", &held), http.StatusCreated)

	kept := func(who string, c *client) {
		t.Helper()
		for _, r := range []struct {
			method, path string
			body         any
		}{
			{"GET", base + "/messages", nil},
			{"POST", base + "/messages", map[string]string{"nonce": "x", "body": "x"}},
			{"PATCH", msg, map[string]string{"body": "x"}},
			{"DELETE", msg, nil},
			{"PUT", msg + "/reactions/🎉", nil},
			{"DELETE", msg + "/reactions/🎉", nil},
			{"GET", base + "/pictures/" + said.ID, nil},
			{"GET", base + "/files/" + held.ID, nil},
			{"PUT", base + "/read", map[string]string{"last_read_id": said.ID}},
			{"PUT", base + "/notify", map[string]string{"level": "all"}},
			{"PATCH", base, map[string]string{"name": "x"}},
			{"DELETE", base, nil},
			{"GET", base + "/members", nil},
			{"PUT", base + "/members/" + p.memberID, nil},
			{"DELETE", base + "/members/" + p.memberID, nil},
			{"GET", "/api/search?in=" + den + "&q=secret", nil},
		} {
			want(t, who+": "+r.method+" "+r.path, c.do(r.method, r.path, r.body, nil), http.StatusNotFound, "not_found")
		}
		want(t, who+" sends a picture", sendForm(t, c, den, nil, "message", draft("n2", ""), "picture", string(pngFile(t, 4))), http.StatusNotFound, "not_found")
		want(t, who+" sends a file", sendFile(t, c, den, "x", "x", "", nil), http.StatusNotFound, "not_found")
		for _, path := range []string{"/api/communities", "/api/communities/" + p.id, "/api/communities/" + p.id + "/members", "/api/communities/" + p.id + "/voice",
			"/api/unreads", "/api/directs", "/api/search?in=" + p.id + "&q=secret"} {
			if r := c.do("GET", path, nil, nil); strings.Contains(r.String(), den) || strings.Contains(r.String(), "secret") {
				t.Errorf("%s: %s tells of it: %s", who, path, r)
			}
		}
	}
	for who, c := range map[string]*client{"member": p.member, "outsider": p.outsider, "banned": p.banned, "kicked": p.kicked, "instance admin": p.instanceAdmin} {
		kept(who, c)
	}
	want(t, "order without it", p.member.do("PUT", "/api/communities/"+p.id+"/channels/order", map[string][]string{"ids": {}}, nil), http.StatusForbidden, "not_allowed")

	want(t, "add an outsider", p.owner.do("PUT", base+"/members/"+p.kickedID, nil, nil), http.StatusNotFound, "not_found")
	want(t, "add", p.admin.do("PUT", base+"/members/"+p.memberID, nil, nil), http.StatusNoContent)
	if ms := history(t, p.member, den, ""); len(ms) != 2 || ms[0].Body != "secret plan" {
		t.Errorf("added, the member reads %+v", ms)
	}
	var in []struct {
		UserID string `json:"user_id"`
	}
	want(t, "who is in it", p.member.do("GET", base+"/members", nil, &in), http.StatusOK)
	if len(in) != 3 || in[0].UserID != p.ownerID || in[1].UserID != p.adminID || in[2].UserID != p.memberID {
		t.Errorf("in it: %+v", in)
	}
	if found := search(t, p.member, p.id, "secret", ""); len(found) != 1 {
		t.Errorf("found %+v", found)
	}
	want(t, "a member takes out", p.member.do("DELETE", base+"/members/"+p.memberID, nil, nil), http.StatusForbidden, "not_allowed")

	want(t, "take out", p.owner.do("DELETE", base+"/members/"+p.memberID, nil, nil), http.StatusNoContent)
	kept("taken out", p.member)
	want(t, "demote", p.owner.do("PATCH", "/api/communities/"+p.id+"/members/"+p.adminID, map[string]string{"role": "member"}, nil), http.StatusNoContent)
	kept("demoted", p.admin)
}

// The socket and the pushes of a private channel reach those in it alone. Someone kept out hears nothing, not even of a
// message that names them; added or taken out, they are told to fetch their channels again, and nothing more.
func TestJourneyPrivateChannelEvents(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	den := privateChannel(t, p.owner, p.id, "text")
	base := "/api/channels/" + den
	phone := "https://web.push.apple.com/member"
	subscribe(t, p.member, phone)
	want(t, "every message", p.member.do("PUT", "/api/communities/"+p.id+"/notify", map[string]string{"level": "all"}, nil), http.StatusNoContent)
	owner, member := p.owner.socket(), p.member.socket()

	m := say(t, p.owner, den, "hi @Member @everyone", "")
	owner.send(`{"t":"typing","d":{"channel_id":"` + den + `"}}`)
	want(t, "edit", p.owner.do("PATCH", base+"/messages/"+m.ID, map[string]string{"body": "hi @Member"}, nil), http.StatusOK)
	want(t, "react", p.owner.do("PUT", base+"/messages/"+m.ID+"/reactions/🎉", nil, nil), http.StatusNoContent)
	want(t, "delete", p.owner.do("DELETE", base+"/messages/"+m.ID, nil, nil), http.StatusNoContent)
	for _, f := range []string{ws.MessageNew, ws.MessageEdit, ws.MessageReact, ws.MessageDelete} {
		owner.expect(f, nil)
	}
	if got := p.app.titles(); len(got) != 0 {
		t.Errorf("pushed to someone kept out: %v", got)
	}
	var e map[string]string
	member.send(`{"t":"typing","d":{"channel_id":"` + den + `"}}`)
	if member.expect(ws.Error, &e); e["code"] != "not_found" { // the first frame since hello: none of the above came
		t.Errorf("typing, kept out: %v", e)
	}

	want(t, "add", p.owner.do("PUT", base+"/members/"+p.memberID, nil, nil), http.StatusNoContent)
	member.expect(ws.Channels, nil)
	m = say(t, p.owner, den, "welcome @Member", "")
	member.expect(ws.MessageNew, nil)
	member.expect(ws.Mention, nil)
	if got := p.app.titles(); !slices.Equal(got, []string{phone + " Owner in #den · Club"}) {
		t.Errorf("pushed: %v", got)
	}

	want(t, "take out", p.owner.do("DELETE", base+"/members/"+p.memberID, nil, nil), http.StatusNoContent)
	member.expect(ws.Channels, nil)
	want(t, "no mention any more", p.owner.do("PATCH", base+"/messages/"+m.ID, map[string]string{"body": "welcome"}, nil), http.StatusOK)
	say(t, p.owner, den, "gone, @Member?", "")
	if got := p.app.titles(); len(got) != 0 {
		t.Errorf("pushed after: %v", got)
	}
	want(t, "the channel goes", p.owner.do("DELETE", base, nil, nil), http.StatusNoContent)
	nothingFrom(t, p.member, member, "member")
}

// A channel added, renamed, moved or deleted reaches the open apps of those who see it: they are told to fetch their
// channels again. Someone not in a private one hears nothing of it, not even that it moved.
func TestJourneyChannelsLive(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	owner, member, outsider := p.owner.socket(), p.member.socket(), p.outsider.socket()
	first := general(t, p.owner, p.id)
	told := func(ss ...*socket) {
		t.Helper()
		for _, s := range ss {
			s.expect(ws.Channels, nil)
		}
	}
	create := func(name string, private bool) string {
		t.Helper()
		var ch struct{ ID string }
		want(t, "create "+name, p.admin.do("POST", "/api/channels", map[string]any{"community_id": p.id, "kind": "text", "name": name, "private": private}, &ch),
			http.StatusCreated)
		return ch.ID
	}
	rename := func(id string) {
		t.Helper()
		want(t, "rename", p.admin.do("PATCH", "/api/channels/"+id, map[string]string{"name": "renamed"}, nil), http.StatusOK)
	}
	order := func(ids ...string) {
		t.Helper()
		want(t, "order", p.admin.do("PUT", "/api/communities/"+p.id+"/channels/order", map[string][]string{"ids": ids}, nil), http.StatusOK)
	}
	remove := func(id string) {
		t.Helper()
		want(t, "delete", p.admin.do("DELETE", "/api/channels/"+id, nil, nil), http.StatusNoContent)
	}

	open := create("open", false)
	told(owner, member)
	rename(open)
	told(owner, member)
	order(open, first)
	told(owner, member)

	// The member hears of none of these: their next frame is of the open channel's end.
	den, attic := create("den", true), create("attic", true)
	told(owner, owner)
	rename(den)
	told(owner)
	order(den, open, attic, first)
	told(owner)
	remove(attic)
	told(owner)
	remove(open)
	told(owner, member)
	nothingFrom(t, p.member, member, "member")

	// In it, they do.
	want(t, "add", p.admin.do("PUT", "/api/channels/"+den+"/members/"+p.memberID, nil, nil), http.StatusNoContent)
	told(member)
	rename(den)
	told(owner, member)
	order(first, den)
	told(owner, member)
	remove(den)
	told(owner, member)

	want(t, "refused", p.member.do("PATCH", "/api/channels/"+first, map[string]string{"name": "x"}, nil), http.StatusForbidden, "not_allowed")
	want(t, "refused", p.admin.do("PUT", "/api/communities/"+p.id+"/channels/order", map[string][]string{"ids": {}}, nil), http.StatusBadRequest, "invalid_channel_order")
	for who, s := range map[*client]*socket{p.owner: owner, p.member: member, p.outsider: outsider} {
		nothingFrom(t, who, s, "someone")
	}
}

// A private voice channel: someone kept out neither joins it nor sees who is in it; taken out, or no longer an admin,
// their call ends at once.
func TestJourneyPrivateVoice(t *testing.T) {
	t.Parallel()
	app := voiceApp(t)
	adm := app.setUp(t)
	ana, bo, cy := app.join(t, adm, "ana@kipitchat.test", "Ana"), app.join(t, adm, "bo@kipitchat.test", "Bo"), app.join(t, adm, "cy@kipitchat.test", "Cy")
	var club community
	want(t, "club", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &club), http.StatusCreated)
	for _, c := range []*client{bo, cy} {
		joins(t, c, newInvite(t, ana, club.ID, map[string]int{}).Code)
	}
	boID := userID(t, bo)
	role := func(r string) {
		t.Helper()
		want(t, "bo "+r, ana.do("PATCH", "/api/communities/"+club.ID+"/members/"+boID, map[string]string{"role": r}, nil), http.StatusNoContent)
	}
	den := privateChannel(t, ana, club.ID, "voice")
	outside := cy.socket()
	ended := func(k *caller) {
		t.Helper()
		var e map[string]string
		if _ = json.Unmarshal(k.until(t, ws.VoiceEnd).D, &e); e["code"] != "not_found" {
			t.Errorf("end %v", e)
		}
	}
	a := call(t, ana, den)
	a.until(t, ws.VoiceState)
	ended(call(t, bo, den))

	for name, way := range map[string]struct{ in, out func() }{
		"taken out": {
			func() {
				want(t, "add", ana.do("PUT", "/api/channels/"+den+"/members/"+boID, nil, nil), http.StatusNoContent)
			},
			func() {
				want(t, "take out", ana.do("DELETE", "/api/channels/"+den+"/members/"+boID, nil, nil), http.StatusNoContent)
			},
		},
		"demoted": {func() { role("admin") }, func() { role("member") }},
	} {
		way.in()
		b := call(t, bo, den)
		b.Talk(true)
		a.heard(t, b.id, a.HeardFrom(b.id)+10)
		way.out()
		ended(b)
		var left map[string]string
		if _ = json.Unmarshal(a.until(t, ws.VoiceLeft).D, &left); left["user_id"] != boID {
			t.Errorf("%s: left %v", name, left)
		}
	}
	for who, n := range map[*client]int{ana: 1, bo: 0, cy: 0} {
		var in []participant
		if want(t, "who is in voice", who.do("GET", "/api/communities/"+club.ID+"/voice", nil, &in), http.StatusOK); len(in) != n {
			t.Errorf("in voice: %+v, want %d", in, n)
		}
	}
	nothingFrom(t, cy, outside, "cy")
}
