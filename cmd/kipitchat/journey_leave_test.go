package main

// Leaving kipitid: kipitchat keeps its people, their communities, friends and conversations, runs without kipitid, and
// knows everyone again when it connects to it later.

import (
	"bytes"
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sqlite"
)

// leaving is a world kipitchat was used in for a while: its own admin and Fay from before kipitid, Fay linked since;
// Ana, kipitid's admin, Bo and Oz, its other admin, who signed in from kipitid; Cy and Di, who never did; Eve, banned
// there. Ana owns a community Bo helps run, Fay and Eve are in and Oz is banned from; they are friends, and write to
// each other.
type leaving struct {
	*world
	path string
	ids  map[string]string // by subject
	// The admin's and Bo's browsers, from before the leave.
	own, bo *client
	// Ana's community, its first channel, and her conversation with Bo.
	club, general, direct string
}

func (l *leaving) asAdmin(subject string) *client {
	l.t.Helper()
	return l.signInFrom(&clienttest.User{Subject: subject, Groups: []string{"kipitchat:admin"}, AMR: []string{"pwd", "mfa"}})
}

// linkAt signs subject in at kipitid, where kipitchat asks for the password of their account, and links it. code passes the
// second factor of an account with one.
func (l *leaving) linkAt(subject, code string) *client {
	l.t.Helper()
	l.k.SignIn(&clienttest.User{Subject: subject, Email: subject + "@kipitchat.test", Name: subject})
	b := l.app.browser(l.t)
	if at := b.visit(kipitid.StartPath); at.String() != appURL+"/link-account" {
		l.t.Fatalf("%s landed on %s", subject, at)
	}
	linked := b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, nil)
	if code == "" {
		want(l.t, "link "+subject, linked, http.StatusOK)
		return b
	}
	want(l.t, "link "+subject, linked, http.StatusAccepted)
	want(l.t, "their second factor", b.do("POST", "/api/auth/mfa", map[string]string{"code": code}, nil), http.StatusOK)
	return b
}

func newLeaving(t *testing.T) *leaving {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kipitchat.db")
	st, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	alone := serveStore(t, st, t.TempDir(), func(*config.Config) {})
	own := alone.setUp(t)
	alone.join(t, own, "sub-fay@kipitchat.test", "Fay")

	k := clienttest.NewKipitid(t, "kipitchat", oidcSecret)
	l := &leaving{path: path, ids: map[string]string{}}
	l.world = connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))
	own.base, l.own = l.app.url, own
	people := map[string]string{"sub-ana": "Ana", "sub-bo": "Bo", "sub-oz": "Oz", "sub-cy": "Cy", "sub-di": "Di", "sub-eve": "Eve", "sub-fay": "Fay"}
	for subject, name := range people {
		k.SetUser(kipitid.User{Subject: subject, Name: name})
	}
	l.pull()
	ana, bo, eve, oz := l.asAdmin("sub-ana"), l.again("sub-bo"), l.again("sub-eve"), l.asAdmin("sub-oz")
	l.bo = bo
	fay := l.linkAt("sub-fay", "")
	for pair, accepted := range map[[2]string]bool{{"sub-ana", "sub-bo"}: true, {"sub-cy", "sub-ana"}: true, {"sub-di", "sub-ana"}: false,
		{"sub-eve", "sub-bo"}: true, {"sub-fay", "sub-cy"}: true} {
		if err := k.Befriend(pair[0], pair[1], accepted); err != nil {
			t.Fatal(err)
		}
	}
	l.pull()
	l.talk(ana, bo, eve, oz, fay)
	k.SetUser(kipitid.User{Subject: "sub-eve", Name: "Eve", Banned: true})
	l.pull()
	for subject := range people {
		u, err := l.bySubject(subject)
		if err != nil {
			t.Fatal(err)
		}
		l.ids[subject] = u.ID
	}
	return l
}

// talk fills Ana's community and the private conversations.
func (l *leaving) talk(ana, bo, eve, oz, fay *client) {
	t := l.t
	t.Helper()
	var c community
	want(t, "create", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &c), http.StatusCreated)
	l.club, l.general = c.ID, general(t, ana, c.ID)
	i := newInvite(t, ana, c.ID, map[string]int{})
	for _, b := range []*client{bo, eve, oz, fay} {
		joins(t, b, i.Code)
	}
	base := "/api/communities/" + c.ID
	want(t, "bo helps run it", ana.do("PATCH", base+"/members/"+userID(t, bo), map[string]string{"role": "admin"}, nil), http.StatusNoContent)
	want(t, "oz banned from it", ana.do("PUT", base+"/bans/"+userID(t, oz), map[string]string{"reason": "spam"}, nil), http.StatusNoContent)
	voiceChannel(t, ana, c.ID)
	hello := say(t, ana, l.general, "hello @everyone", "")
	read(t, fay, l.general, hello.ID)
	say(t, eve, l.general, "hi", hello.ID)
	gone := say(t, bo, l.general, "oops", "")
	want(t, "delete", bo.do("DELETE", "/api/channels/"+l.general+"/messages/"+gone.ID, nil, nil), http.StatusNoContent)
	want(t, "mute the channel", bo.do("PUT", "/api/channels/"+l.general+"/notify", map[string]string{"level": "none"}, nil), http.StatusNoContent)
	want(t, "mute the community", fay.do("PUT", base+"/notify", map[string]string{"level": "none"}, nil), http.StatusNoContent)
	subscribe(t, bo, "https://web.push.apple.com/bo")

	cy, err := l.bySubject("sub-cy")
	if err != nil {
		t.Fatal(err)
	}
	var withBo, withCy domain.Direct
	want(t, "ana and bo's", ana.do("PUT", "/api/directs/"+userID(t, bo), nil, &withBo), http.StatusOK)
	want(t, "fay and cy's, who never came", fay.do("PUT", "/api/directs/"+cy.ID, nil, &withCy), http.StatusOK)
	l.direct = withBo.ChannelID
	say(t, ana, l.direct, "just us", "")
	say(t, bo, l.direct, "yes", "")
	say(t, fay, withCy.ChannelID, "come!", "")
	l.app.sentPushes()
}

// again signs subject in from kipitid.
func (l *leaving) again(subject string) *client {
	l.t.Helper()
	return l.signInFrom(&clienttest.User{Subject: subject})
}

// seen is what c sees of the community, its members and roles, and what is written there and to Ana or Bo.
func (l *leaving) seen(c *client) string {
	l.t.Helper()
	var out strings.Builder
	for _, path := range []string{"/api/communities/" + l.club, "/api/communities/" + l.club + "/members", "/api/channels/" + l.general + "/messages",
		"/api/channels/" + l.direct + "/messages", "/api/directs", "/api/unreads"} {
		r := c.do("GET", path, nil, nil)
		want(l.t, path, r, http.StatusOK)
		out.WriteString(path + ": " + r.String() + "\n")
	}
	return out.String()
}

// withoutAvatarIDs is what seen gives once kipitchat left kipitid.
func withoutAvatarIDs(seen string) string {
	return regexp.MustCompile(`"(author_)?avatar_id":"[^"]*",`).ReplaceAllString(seen, "")
}

// leave is the command, run beside the app on its own connection, with kipitid's address in the settings.
func (l *leaving) leave(email, issuer string) (string, error) {
	l.t.Helper()
	st, err := sqlite.Open(l.t.Context(), l.path)
	if err != nil {
		l.t.Fatal(err)
	}
	defer st.Close()
	var out bytes.Buffer
	err = leaveKipitid(l.t.Context(), config.Config{AppURL: appURL, OIDCIssuer: issuer}, st, email, &out, slog.New(slog.DiscardHandler))
	return out.String(), err
}

// choose opens link (or what the command printed) and sets the password, with an email for someone who has none.
func choose(t *testing.T, app *testApp, link, email string) *client {
	t.Helper()
	_, fragment, _ := strings.Cut(link, "/reset-password#")
	fragment, _, _ = strings.Cut(fragment, "\n")
	q, err := url.ParseQuery(fragment)
	if err != nil || q.Get("token") == "" || (q.Get("email") != "") != (email != "") {
		t.Fatalf("the link in %q: %v", link, err)
	}
	c := app.client(t)
	want(t, "choose a password", c.do("POST", "/api/auth/password/reset", map[string]string{"token": q.Get("token"), "password": password, "email": email}, nil),
		http.StatusOK)
	return c
}

// A leave refused or interrupted changes nothing, in any table.
func TestJourneyLeaveKipitidAllOrNothing(t *testing.T) {
	t.Parallel()
	l := newLeaving(t)
	before := rows(t, l.path)
	for what, c := range map[string][2]string{
		"no one's email":            {"nobody@kipitchat.test", l.k.URL},
		"not an email":              {"sub-ana", l.k.URL},
		"someone banned at kipitid": {"sub-eve@kipitchat.test", l.k.URL},
		"another kipitid's address": {"sub-ana@kipitchat.test", "https://id.example.com"},
		"no address":                {"sub-ana@kipitchat.test", ""},
	} {
		if out, err := l.leave(c[0], c[1]); err == nil || out != "" {
			t.Errorf("%s: left, %q", what, out)
		}
	}
	db, err := sql.Open("sqlite", l.path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Its last write fails, all the others done.
	if _, err := db.ExecContext(t.Context(), `CREATE TRIGGER stop BEFORE UPDATE OF issuer ON identities BEGIN SELECT RAISE(ABORT, 'stopped'); END`); err != nil {
		t.Fatal(err)
	}
	if out, err := l.leave("sub-ana@kipitchat.test", l.k.URL); err == nil || !strings.Contains(err.Error(), "stopped") || out != "" {
		t.Errorf("interrupted: %q, %v", out, err)
	}
	if ts := differ(before, rows(t, l.path)); len(ts) != 0 {
		t.Errorf("a leave that failed changed %v", ts)
	}
	l.pull() // still connected
}

func TestJourneyLeaveKipitid(t *testing.T) {
	l := newLeaving(t)
	bos, owns := l.bo.socket(), l.own.socket()
	boSaw := l.seen(l.bo)
	if boSaw == withoutAvatarIDs(boSaw) {
		t.Error("bo sees no avatar id to leave")
	}
	before := rows(t, l.path)
	out, err := l.leave("sub-ana@kipitchat.test", l.k.URL)
	if err != nil {
		t.Fatal(err)
	}
	after := rows(t, l.path)

	// Communities, roles, friends, conversations and the rest: every row the same, but for how people sign in.
	if ts := differ(before, after); !slices.Equal(ts, []string{"audit_events", "identities", "password_resets", "sessions", "settings", "user_groups", "users"}) {
		t.Errorf("leaving changed %v", ts)
	}
	for _, name := range []string{"communities", "members", "bans", "community_invites", "channels", "messages", "directs", "mentions", "read_states",
		"notify_prefs", "friendships", "push_subscriptions"} {
		if len(after[name]) == 0 {
			t.Errorf("no %s to keep", name)
		}
	}
	if got := edited(after["identities"], " issuer=left:", " issuer="); !slices.Equal(got, before["identities"]) {
		t.Errorf("identities = %v\nwere %v", got, before["identities"])
	}
	const ban = `banned_at=\S.*? ban_reason=|kipitid_banned=\d|avatar_id=\S*`
	if got, was := edited(after["users"], ban, ""), edited(before["users"], ban, ""); !slices.Equal(got, was) {
		t.Errorf("users = %v\nwere %v", got, was)
	}
	if n := len(after["audit_events"]) - len(before["audit_events"]); n != 2 {
		t.Errorf("%d events in the audit log, want the leave and the link", n)
	}

	// A server still running closes the sockets of the sessions that ended, no other (else within 30 s, at their
	// heartbeat), brings no one back, and signs no one in at kipitid.
	bos.send(`{"t":"typing","d":{"channel_id":"` + l.direct + `"}}`)
	if got := bos.closedWith(); got != ws.StatusSignedOut {
		t.Errorf("bo's socket closed with %d", got)
	}
	owns.send(`{"t":"nope"}`)
	owns.expect(ws.Error, nil)
	l.k.SetUser(kipitid.User{Subject: "sub-new", Name: "New"})
	if err := l.app.sync(context.Background()); err == nil || !strings.Contains(err.Error(), accounts.ErrLeftKipitid.Error()) {
		t.Errorf("synced after leaving: %v", err)
	}
	l.k.SignIn(&clienttest.User{Subject: "sub-bo", Email: "sub-bo@kipitchat.test"})
	b := l.app.browser(t)
	b.visit(kipitid.StartPath)
	want(t, "signed in at the kipitid left", b.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)
	if ts := differ(after, rows(t, l.path)); len(ts) > 1 || len(ts) == 1 && ts[0] != "audit_events" {
		t.Errorf("a server still running changed %v", ts)
	}

	app := l.app.restarted(t, func(*config.Config) {})
	l.back(l.withoutKipitid(app, out, boSaw))
}

// withoutKipitid lets the admin, then members, back in to the accounts they had, Bo to what they saw. It returns a recovery code of Ana's.
func (l *leaving) withoutKipitid(app *testApp, out, boSaw string) string {
	t := l.t
	ana := choose(t, app, out, "")
	if u := me(t, ana); u.ID != l.ids["sub-ana"] || !u.admin() {
		t.Fatalf("ana is %+v", u)
	}
	code := secondFactor(t, ana)
	var people []struct {
		ID, Name, Email string
		Pending         bool
		BannedAt        *time.Time
		Groups          []string
	}
	want(t, "members", ana.do("GET", "/api/admin/users", nil, &people), http.StatusOK)
	var pending []string
	for _, p := range people {
		if p.Pending {
			pending = append(pending, p.Name)
		}
		if (p.BannedAt != nil) != (p.Name == "Eve") || slices.Contains(p.Groups, "admin") != (p.Name == "Ana" || p.Name == "Admin") {
			t.Errorf("%+v", p)
		}
	}
	slices.Sort(pending)
	if len(people) != 8 || !slices.Equal(pending, []string{"Bo", "Cy", "Di", "Eve", "Fay", "Oz"}) {
		t.Fatalf("%d people, pending %v", len(people), pending)
	}
	passwordLink := func(subject string) string {
		var l2 struct{ Link string }
		want(t, "password link", ana.do("POST", "/api/admin/users/"+l.ids[subject]+"/password-link", map[string]string{}, &l2), http.StatusOK)
		return l2.Link
	}
	bo := choose(t, app, passwordLink("sub-bo"), "")
	if u := me(t, bo); u.ID != l.ids["sub-bo"] || len(connections(t, bo).Friends) != 2 {
		t.Errorf("bo is %+v, with %+v", u, connections(t, bo))
	}
	if got := l.seen(bo); got != withoutAvatarIDs(boSaw) { // kipitid's, as the pictures
		t.Errorf("bo sees %s\nsaw %s", got, boSaw)
	}
	var st struct {
		Friends bool
		Account string
	}
	want(t, "state", bo.do("GET", "/api/auth/state", nil, &st), http.StatusOK)
	if !st.Friends || st.Account != "" {
		t.Errorf("state = %+v", st)
	}
	bos, anas := bo.socket(), ana.socket()
	say(t, ana, l.direct, "still us", "")
	bos.expect(ws.MessageNew, nil)
	anas.expect(ws.MessageNew, nil)
	want(t, "bo, still running it", bo.do("POST", "/api/communities/"+l.club+"/invites", map[string]int{}, nil), http.StatusCreated)
	want(t, "bo's profile, their own now", bo.do("PATCH", "/api/me", map[string]any{"name": "Bobby"}, nil), http.StatusOK)
	cy := choose(t, app, passwordLink("sub-cy"), "sub-cy@kipitchat.test")
	if u := me(t, cy); u.ID != l.ids["sub-cy"] || u.Email != "sub-cy@kipitchat.test" || len(connections(t, cy).Friends) != 2 {
		t.Errorf("cy is %+v, with %+v", u, connections(t, cy))
	}
	want(t, "a link for someone banned", ana.do("POST", "/api/admin/users/"+l.ids["sub-eve"]+"/password-link", map[string]string{}, nil), http.StatusConflict, "banned_user")
	// Friends are kipitchat's own now.
	want(t, "ana accepts di", ana.do("PUT", "/api/social/friends/"+l.ids["sub-di"], nil, nil), http.StatusOK)
	anas.expect(ws.Friends, nil)
	want(t, "bo asks cy", bo.do("PUT", "/api/social/friends/"+l.ids["sub-cy"], nil, nil), http.StatusOK)

	// Run again with kipitid out of the settings, the command gives a new link.
	t.Setenv("KIPITCHAT_DATA_DIR", filepath.Dir(l.path))
	t.Setenv("KIPITCHAT_APP_URL", appURL)
	if err := leaveCmd([]string{"sub-ana@kipitchat.test"}); err != nil {
		t.Errorf("run again: %v", err)
	}
	want(t, "ana, still in", ana.do("GET", "/api/admin/users", nil, nil), http.StatusOK)
	return code
}

// back connects kipitchat to the kipitid it left: the same people, each once.
func (l *leaving) back(code string) {
	t := l.t
	l.world = connectTo(t, l.k, l.app.restarted(t, withOIDC(l.k.Provider, false)))
	l.pull()
	if u := me(t, l.again("sub-oz")); u.ID != l.ids["sub-oz"] || u.admin() {
		t.Errorf("oz is %+v", u)
	}
	fay := l.again("sub-fay")
	if u := me(t, fay); u.ID != l.ids["sub-fay"] {
		t.Errorf("fay is %+v", u)
	}
	// Until Cy links again, kipitid's Cy is beside the account kept here: a friendship with that one is ended here.
	if c := connections(t, fay); len(c.Friends) != 2 {
		t.Errorf("fay's friends: %+v", c)
	}
	want(t, "unfriend the account not linked again", fay.do("DELETE", "/api/social/friends/"+l.ids["sub-cy"], nil, nil), http.StatusNoContent)
	if c := connections(t, fay); names(c.Friends) != "Cy " || len(l.k.Friendships()) != 5 {
		t.Errorf("fay's friends: %+v, kipitid's %+v", c, l.k.Friendships())
	}
	for subject, code := range map[string]string{"sub-ana": code, "sub-bo": "", "sub-cy": ""} {
		if u := me(t, l.linkAt(subject, code)); u.ID != l.ids[subject] || u.admin() != (subject == "sub-ana") {
			t.Errorf("%s is %+v", subject, u)
		}
	}
	for subject, id := range l.ids {
		if u, err := l.bySubject(subject); err != nil || u.ID != id {
			t.Errorf("%s is %s, %v, was %s", subject, u.ID, err, id)
		}
	}
	ana := l.asAdmin("sub-ana")
	if ms := history(t, ana, l.direct, ""); len(ms) != 3 || len(conversations(t, ana)) != 3 {
		t.Errorf("ana's with bo: %+v; all: %+v", ms, conversations(t, ana))
	}
	if !slices.ContainsFunc(l.k.Friendships(), func(f kipitid.Friendship) bool { return f.Requester == "sub-di" && f.Accepted }) {
		t.Errorf("di, accepted while away, isn't at kipitid: %+v", l.k.Friendships())
	}
	// kipitchat's own admin, the seven, and New, who came to kipitid since.
	if us := rows(t, l.path)["users"]; len(us) != 9 {
		t.Errorf("%d people: %v", len(us), us)
	}
	if ps := l.k.Friendships(); len(ps) != 6 {
		t.Errorf("kipitid's friendships, those made since too: %+v", ps)
	}
	if u, _ := l.bySubject("sub-bo"); u.Name != "Bo" {
		t.Errorf("bo's profile isn't kipitid's again: %+v", u)
	}
}

// A sign-in from kipitid waiting for its second factor when kipitchat leaves lets no one in after.
func TestJourneyLeaveKipitidMidSignIn(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "kipitchat.db")
	st, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	alone := serveStore(t, st, t.TempDir(), func(*config.Config) {})
	gil := alone.join(t, alone.setUp(t), "sub-gil@kipitchat.test", "Gil")
	code := secondFactor(t, gil)
	k := clienttest.NewKipitid(t, "kipitchat", oidcSecret)
	// Linked in the store: linking through the pages takes the authenticator app away.
	if _, err := st.LinkIdentity(t.Context(), accounts.ExternalIdentity{UserID: me(t, gil).ID, Issuer: k.URL, Subject: "sub-gil"}); err != nil {
		t.Fatal(err)
	}
	k.SetUser(kipitid.User{Subject: "sub-gil", Name: "Gil"})
	l := &leaving{path: path, world: connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))}
	l.signIn("sub-ana", "Ana")
	l.pull()
	k.SignIn(&clienttest.User{Subject: "sub-gil", Email: "sub-gil@kipitchat.test", Name: "Gil", Groups: []string{"kipitchat:admin"}})
	b := l.app.browser(t)
	b.visit(kipitid.StartPath)
	var state struct{ MFA []string }
	want(t, "state", b.do("GET", "/api/auth/state", nil, &state), http.StatusOK)
	if len(state.MFA) == 0 {
		t.Fatal("gil isn't asked for their second factor")
	}
	if _, err := l.leave("sub-ana@kipitchat.test", k.URL); err != nil {
		t.Fatal(err)
	}
	if r := b.do("POST", "/api/auth/mfa", map[string]string{"code": code}, nil); r.status < 400 {
		t.Errorf("the second factor, after leaving: %d %s", r.status, r)
	}
	want(t, "signed in from the kipitid left", b.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)
	if u, err := st.GetUserByEmail(t.Context(), "sub-gil@kipitchat.test"); err != nil || u.IsAdmin() {
		t.Errorf("gil = %+v, %v", u, err)
	}
}

// A server whose provider isn't kipitid has none to leave: its people would be left with no way in.
func TestLeaveAnotherProvider(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "kipitchat.db")
	st, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	idp := clienttest.New(t, "kipitchat", oidcSecret)
	app := serveStore(t, st, t.TempDir(), withOIDC(idp, false))
	idp.SignIn(&clienttest.User{Subject: "ana", Email: "ana@kipitchat.test", Name: "Ana", Groups: []string{"kipitchat:admin"}})
	ana := app.browser(t)
	ana.visit(kipitid.StartPath)
	before := rows(t, path)
	l := &leaving{world: &world{t: t}, path: path}
	if out, err := l.leave("ana@kipitchat.test", idp.URL); err == nil || !strings.Contains(err.Error(), "never connected to kipitid") || out != "" {
		t.Errorf("left: %q, %v", out, err)
	}
	if ts := differ(before, rows(t, path)); len(ts) != 0 {
		t.Errorf("changed %v", ts)
	}
	want(t, "ana, still in", ana.do("GET", "/api/me", nil, nil), http.StatusOK)
}
