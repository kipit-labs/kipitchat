package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/kipit-labs/kipitid/accounts"
	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
)

// socket is a browser tab's WebSocket.
type socket struct {
	t *testing.T
	c *websocket.Conn
}

type frame struct {
	T string
	D json.RawMessage
}

// dialSocket opens c's socket as a page at origin does, and returns the upgrade's status.
func (c *client) dialSocket(origin string) (*websocket.Conn, int, error) {
	conn, res, err := websocket.Dial(c.t.Context(), "ws"+strings.TrimPrefix(c.base, "http")+"/api/ws",
		&websocket.DialOptions{HTTPClient: c.http, HTTPHeader: http.Header{"Origin": {origin}}})
	if res == nil {
		return conn, 0, err
	}
	if res.Body != nil { // nil once upgraded
		_ = res.Body.Close()
	}
	return conn, res.StatusCode, err
}

// socket opens c's socket and reads its hello.
func (c *client) socket() *socket {
	c.t.Helper()
	conn, _, err := c.dialSocket(c.base)
	if err != nil {
		c.t.Fatalf("socket: %v", err)
	}
	c.t.Cleanup(func() { _ = conn.CloseNow() })
	s := &socket{t: c.t, c: conn}
	if f := s.next(); f.T != ws.Hello {
		c.t.Fatalf("first frame %+v", f)
	}
	return s
}

func (s *socket) next() frame {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(s.t.Context(), 5*time.Second)
	defer cancel()
	_, b, err := s.c.Read(ctx)
	if err != nil {
		s.t.Fatalf("read: %v", err)
	}
	var f frame
	if err := json.Unmarshal(b, &f); err != nil {
		s.t.Fatal(err)
	}
	return f
}

// expect reads the next frame, which must be of type t, into d.
func (s *socket) expect(t string, d any) {
	s.t.Helper()
	f := s.next()
	if f.T != t {
		s.t.Fatalf("got %s %s, want %s", f.T, f.D, t)
	}
	if d != nil {
		if err := json.Unmarshal(f.D, d); err != nil {
			s.t.Fatal(err)
		}
	}
}

// closedWith is the status the server closed s with.
func (s *socket) closedWith() websocket.StatusCode {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(s.t.Context(), 5*time.Second)
	defer cancel()
	for {
		if _, _, err := s.c.Read(ctx); err != nil {
			if ctx.Err() != nil {
				s.t.Fatal("still open")
			}
			return websocket.CloseStatus(err)
		}
	}
}

func (s *socket) send(f string) {
	s.t.Helper()
	if err := s.c.Write(s.t.Context(), websocket.MessageText, []byte(f)); err != nil {
		s.t.Fatal(err)
	}
}

// nothingFrom proves s got nothing of what came before: c, its owner, makes a community of their own and writes there;
// their own message must be s's next frame.
func nothingFrom(t *testing.T, c *client, s *socket, who string) {
	t.Helper()
	var own community
	want(t, who+"'s own community", c.do("POST", "/api/communities", map[string]string{"name": who}, &own), http.StatusCreated)
	m := say(t, c, general(t, c, own.ID), "mine", "")
	var got message
	s.expect(ws.MessageNew, &got)
	if got.ID != m.ID {
		t.Fatalf("%s got %+v first", who, got)
	}
}

type removed struct {
	CommunityID string `json:"community_id"`
	UserID      string `json:"user_id"`
	// The account went, and its messages with it.
	Erased bool
}

// A community's events reach its members online, and only them: outsiders, the banned and the kicked get nothing of
// it; someone kicked, banned or leaving while connected is told, and gets nothing more.
func TestJourneySocketEvents(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	owner, admin, member := p.owner.socket(), p.admin.socket(), p.member.socket()
	outsiders := map[string]*client{"outsider": p.outsider, "banned": p.banned, "kicked": p.kicked}
	theirs := map[string]*socket{}
	for who, c := range outsiders {
		theirs[who] = c.socket()
	}

	m := say(t, p.member, gen, "hi", "")
	for _, s := range []*socket{owner, admin, member} { // the writer's own tabs too
		var got message
		s.expect(ws.MessageNew, &got)
		if got.ID != m.ID || got.Body != "hi" || got.AuthorName != "Member" {
			t.Errorf("message.new = %+v", got)
		}
	}
	member.send(`{"t":"typing","d":{"channel_id":"` + gen + `"}}`)
	var typing map[string]string
	owner.expect(ws.Typing, &typing)
	if typing["user_id"] != p.memberID || typing["name"] != "Member" || typing["channel_id"] != gen || typing["community_id"] != p.id {
		t.Errorf("typing = %v", typing)
	}
	admin.expect(ws.Typing, nil)
	theirs["outsider"].send(`{"t":"typing","d":{"channel_id":"` + gen + `"}}`)
	var e map[string]string
	theirs["outsider"].expect(ws.Error, &e)
	if e["code"] != "not_found" {
		t.Errorf("an outsider typing: %v", e)
	}
	want(t, "edit", p.member.do("PATCH", "/api/channels/"+gen+"/messages/"+m.ID, map[string]string{"body": "hi all"}, nil), http.StatusOK)
	var edited message
	owner.expect(ws.MessageEdit, &edited)
	if edited.ID != m.ID || edited.Body != "hi all" {
		t.Errorf("message.edit = %+v", edited)
	}
	want(t, "delete", p.admin.do("DELETE", "/api/channels/"+gen+"/messages/"+m.ID, nil, nil), http.StatusNoContent)
	var gone map[string]string
	owner.expect(ws.MessageDelete, &gone)
	if gone["id"] != m.ID || gone["channel_id"] != gen || gone["community_id"] != p.id {
		t.Errorf("message.delete = %v", gone)
	}
	member.expect(ws.MessageEdit, nil)
	member.expect(ws.MessageDelete, nil)
	admin.expect(ws.MessageEdit, nil)
	admin.expect(ws.MessageDelete, nil)
	for who, c := range outsiders {
		nothingFrom(t, c, theirs[who], who)
	}

	// Kicked, banned or leaving while connected: told at once, then nothing more.
	dummy := p.app.join(t, p.instanceAdmin, "dummy@kipitchat.test", "Dummy")
	joins(t, dummy, newInvite(t, p.owner, p.id, map[string]int{}).Code)
	leaver := dummy.socket()
	want(t, "kick", p.owner.do("DELETE", "/api/communities/"+p.id+"/members/"+p.memberID, nil, nil), http.StatusNoContent)
	want(t, "ban", p.owner.do("PUT", "/api/communities/"+p.id+"/bans/"+p.adminID, map[string]string{}, nil), http.StatusNoContent)
	want(t, "leave", dummy.do("DELETE", "/api/communities/"+p.id+"/members/"+userID(t, dummy), nil, nil), http.StatusNoContent)
	// Each hears of those who went before them, then of themself.
	for who, c := range map[string]struct {
		s      *socket
		before int
		id     string
	}{"kicked": {member, 0, p.memberID}, "banned": {admin, 1, p.adminID}, "left": {leaver, 2, userID(t, dummy)}} {
		for i := range c.before + 1 {
			var r removed
			c.s.expect(ws.MemberRemove, &r)
			if r.CommunityID != p.id || (i == c.before) != (r.UserID == c.id) {
				t.Errorf("%s: %+v", who, r)
			}
		}
	}
	for range 3 {
		owner.expect(ws.MemberRemove, nil)
	}
	say(t, p.owner, gen, "after", "")
	owner.expect(ws.MessageNew, nil)
	for who, c := range map[string]*client{"kicked": p.member, "banned": p.admin, "left": dummy} {
		nothingFrom(t, c, map[string]*socket{"kicked": member, "banned": admin, "left": leaver}[who], who)
	}
}

// The socket needs a session, from the app's own origin; each person holds 8 at most.
func TestJourneySocketLimits(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitchat.test", "Ana")
	want(t, "signed out", app.client(t).do("GET", "/api/ws", nil, nil), http.StatusUnauthorized, "signed_out")
	if _, status, err := ana.dialSocket("https://evil.example"); err == nil || status != http.StatusForbidden {
		t.Errorf("from another site: %d, %v", status, err)
	}
	for range 8 {
		ana.socket()
	}
	if _, status, err := ana.dialSocket(ana.base); err == nil || status != http.StatusTooManyRequests {
		t.Fatalf("ninth socket: %d, %v", status, err)
	}
	adm.socket()
}

// kipitid ending someone's sessions closes their sockets at once: a sign-out everywhere, a ban, a deletion.
func TestJourneyKipitidClosesSockets(t *testing.T) {
	t.Parallel()
	w := connected(t)
	ana := w.signIn("sub-ana", "Ana")
	boC := w.signIn("sub-bo", "Bo")
	bo := boC.socket()
	w.pull()
	s := ana.socket()
	w.k.SignOutEverywhere("sub-ana")
	w.pull()
	if code := s.closedWith(); code != ws.StatusSignedOut {
		t.Errorf("signed out everywhere: %v", code)
	}
	s = w.signInFrom(&clienttest.User{Subject: "sub-ana"}).socket()
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana", Banned: true})
	w.pull()
	if code := s.closedWith(); code != ws.StatusSignedOut {
		t.Errorf("banned: %v", code)
	}
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana"})
	w.pull()
	anaC := w.signInFrom(&clienttest.User{Subject: "sub-ana"})
	var club community
	want(t, "Ana's community", anaC.do("POST", "/api/communities", map[string]string{"name": "Club"}, &club), http.StatusCreated)
	joins(t, boC, newInvite(t, anaC, club.ID, map[string]int{}).Code)
	s = anaC.socket()
	anaID := userID(t, anaC)
	w.k.DeleteUser("sub-ana")
	w.pull()
	if code := s.closedWith(); code != ws.StatusSignedOut {
		t.Errorf("deleted: %v", code)
	}
	// Bo is told she went, with her messages.
	var r removed
	bo.expect(ws.MemberRemove, &r)
	if r != (removed{CommunityID: club.ID, UserID: anaID, Erased: true}) {
		t.Errorf("Ana deleted: %+v", r)
	}
	// Bo's stays open: a frame still reaches it.
	bo.send(`{"t":"nope"}`)
	bo.expect(ws.Error, nil)
}

// Deleting your account tells the communities you were in, whose pages drop your messages.
func TestJourneyDeletedAccountTold(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	adm := app.setUp(t)
	ana, bo := app.join(t, adm, "ana@kipitchat.test", "Ana"), app.join(t, adm, "bo@kipitchat.test", "Bo")
	anaID := userID(t, ana)
	var club community
	want(t, "Ana's community", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &club), http.StatusCreated)
	joins(t, bo, newInvite(t, ana, club.ID, map[string]int{}).Code)
	s := bo.socket()
	want(t, "Ana deletes her account", ana.do("DELETE", "/api/me", map[string]string{"password": password}, nil), http.StatusNoContent)
	var r removed
	s.expect(ws.MemberRemove, &r)
	if r != (removed{CommunityID: club.ID, UserID: anaID, Erased: true}) {
		t.Errorf("Ana deleted: %+v", r)
	}
}

// Sessions ended here close their sockets at once, not at the next heartbeat: a sign-out of other browsers, an admin
// signing someone out or banning them, an account deleted.
func TestJourneySessionsEndedHereCloseSockets(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitchat.test", "Ana")
	anaID := userID(t, ana)
	other := app.client(t) // Ana's other browser
	want(t, "sign in", other.do("POST", "/api/auth/login", map[string]string{"email": "ana@kipitchat.test", "password": password}, nil),
		http.StatusOK)
	s := ana.socket()
	want(t, "sign out the others", other.do("DELETE", "/api/me/sessions", nil, nil), http.StatusNoContent)
	if code := s.closedWith(); code != ws.StatusSignedOut {
		t.Errorf("signed out by another browser: %v", code)
	}
	s = other.socket()
	want(t, "admin signs her out", adm.do("DELETE", "/api/admin/users/"+anaID+"/sessions", nil, nil), http.StatusNoContent)
	if code := s.closedWith(); code != ws.StatusSignedOut {
		t.Errorf("signed out by an admin: %v", code)
	}
	bo := app.join(t, adm, "bo@kipitchat.test", "Bo")
	s = bo.socket()
	want(t, "Bo deletes his account", bo.do("DELETE", "/api/me", map[string]string{"password": password}, nil), http.StatusNoContent)
	if code := s.closedWith(); code != ws.StatusSignedOut {
		t.Errorf("deleted: %v", code)
	}
}

// An open socket alone isn't its person using kipitchat: checking its session neither keeps an idle one alive nor changes
// the address it was last used from. Idle too long, the session ends, and the socket with it.
func TestJourneyIdleSocketExpires(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	ana := app.join(t, app.setUp(t), "ana@kipitchat.test", "Ana")
	id := userID(t, ana)
	session := func() accounts.Session {
		t.Helper()
		list, err := app.st.ListSessions(t.Context(), id)
		if err != nil || len(list) != 1 {
			t.Fatalf("sessions %+v, %v", list, err)
		}
		return list[0]
	}
	s, other := ana.socket(), ana.socket() // two tabs: each may type once a second
	idleFor := func(d time.Duration) time.Time {
		t.Helper()
		at := time.Now().Add(-d).UTC().Truncate(time.Second)
		if err := app.st.TouchSession(t.Context(), session().TokenHash, at, "192.0.2.7"); err != nil {
			t.Fatal(err)
		}
		return at
	}
	const typing = `{"t":"typing","d":{"channel_id":"none"}}` // the server checks the session first
	at := idleFor(accounts.IdleTTL - time.Hour)
	s.send(typing)
	s.expect(ws.Error, nil)
	if got := session(); !got.LastUsedAt.Equal(at) || got.IP != "192.0.2.7" {
		t.Errorf("used at %v from %s, by its socket alone", got.LastUsedAt, got.IP)
	}
	idleFor(accounts.IdleTTL + time.Hour)
	other.send(typing)
	if code := other.closedWith(); code != ws.StatusSignedOut {
		t.Errorf("idle too long: %v", code)
	}
}
