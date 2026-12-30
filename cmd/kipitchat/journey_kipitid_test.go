package main

// Connected to kipitid: its people, profiles, bans, sign-outs and deletions come from its sync. clienttest's fake
// kipitid stands in for it; the client module's own journey runs against kipitid itself.

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/domain"
)

type world struct {
	t   *testing.T
	k   *clienttest.Kipitid
	app *testApp
}

// connected serves the app signing in at a fake kipitid with an empty world.
func connected(t *testing.T) *world {
	t.Helper()
	k := clienttest.NewKipitid(t, "kipitchat", oidcSecret)
	return connectTo(t, k, newTestAppWith(t, withOIDC(k.Provider, false)))
}

func connectTo(t *testing.T, k *clienttest.Kipitid, app *testApp) *world {
	t.Helper()
	if app.sync == nil {
		t.Fatal("not connected")
	}
	// The app's own first sync, under way since it started: who signs in meanwhile may be signed out (kipitid#172).
	if err := app.sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	k.PokeURL = app.url + kipitid.PokePath
	return &world{t: t, k: k, app: app}
}

// signIn makes someone of the world, who signs in to kipitchat in a new browser.
func (w *world) signIn(subject, name string) *client {
	w.t.Helper()
	w.k.SetUser(kipitid.User{Subject: subject, Name: name})
	return w.signInFrom(&clienttest.User{Subject: subject})
}

// signInFrom signs u in to kipitchat in a new browser, from their kipitid session u.SID ("" for one kipitid never
// named).
func (w *world) signInFrom(u *clienttest.User) *client {
	w.t.Helper()
	u.Email, u.Name = u.Subject+"@kipitchat.test", u.Subject
	w.k.SignIn(u)
	b := w.app.browser(w.t)
	if at := b.visit(kipitid.StartPath); at.String() != appURL+"/" {
		w.t.Fatalf("%s signed in to %s", u.Subject, at)
	}
	return b
}

// bySubject is the user kipitid's subject is here.
func (w *world) bySubject(subject string) (domain.User, error) {
	id, err := w.app.st.People(w.k.URL).UserID(context.Background(), subject)
	if err != nil {
		return domain.User{}, err
	}
	return w.app.st.GetUser(context.Background(), id)
}

// pull is kipitid poking the app, and the app done pulling.
func (w *world) pull() {
	w.t.Helper()
	if err := w.k.Poke(); err != nil {
		w.t.Fatal(err)
	}
	if err := w.app.sync(context.Background()); err != nil {
		w.t.Fatal(err)
	}
}

func me(t *testing.T, c *client) user {
	t.Helper()
	var u user
	want(t, "me", c.do("GET", "/api/me", nil, &u), http.StatusOK)
	return u
}

// The profile kipitid holds is edited on its account page and comes only from the sync: kipitchat refuses it.
func TestJourneyKipitidProfile(t *testing.T) {
	t.Parallel()
	w := connected(t)
	ana := w.signIn("sub-ana", "Ana")
	var st struct{ Account string }
	want(t, "state", ana.do("GET", "/api/auth/state", nil, &st), http.StatusOK)
	if st.Account != w.k.URL+"/account?from=kipitchat" {
		t.Errorf("account page = %q", st.Account)
	}
	for _, field := range []map[string]any{{"name": "Ana B"}, {"language": "fr"}} {
		want(t, "profile here", ana.do("PATCH", "/api/me", field, nil), http.StatusForbidden, "profile_at_provider")
	}
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana C", Language: "fr"})
	w.pull()
	if got := me(t, ana); got.Name != "Ana C" || got.Language != "fr" {
		t.Errorf("after kipitid's change: %+v", got)
	}
}

// A person's id at kipitid, which their avatar is drawn from, comes wherever they show.
func TestJourneyAvatarID(t *testing.T) {
	t.Parallel()
	w := connected(t)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.pull()
	var club community
	want(t, "create", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &club), http.StatusCreated)
	joins(t, bo, newInvite(t, ana, club.ID, map[string]int{}).Code)
	gen := general(t, ana, club.ID)
	say(t, bo, gen, "yes", say(t, ana, gen, "hi", "").ID)
	avatarID := regexp.MustCompile(`"(author_)?avatar(_id|Id)":"sub-ana"`)
	for path, n := range map[string]int{"/api/social/people/" + me(t, ana).ID: 1, "/api/social/connections": 1, "/api/directs": 1,
		"/api/channels/" + gen + "/messages": 2, "/api/communities/" + club.ID + "/members": 1} { // 2: her message, and the reply to it
		if r := bo.do("GET", path, nil, nil).String(); len(avatarID.FindAllString(r, -1)) != n {
			t.Errorf("%s: want her avatar id %d times: %s", path, n, r)
		}
	}
	for _, path := range []string{"/api/me", "/api/auth/state"} {
		if r := ana.do("GET", path, nil, nil).String(); !avatarID.MatchString(r) {
			t.Errorf("%s, her own: %s", path, r)
		}
	}
}

// A sign-out everywhere ends the sessions made before it, a ban all of them; deleting someone at kipitid deletes them
// here, even when the app only learns it from a snapshot.
func TestJourneyKipitidSignOutsAndDeletion(t *testing.T) {
	t.Parallel()
	w := connected(t)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	w.pull()

	w.k.SignOutEverywhere("sub-ana")
	w.pull()
	want(t, "ana, signed out everywhere", ana.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	again := w.signInFrom(&clienttest.User{Subject: "sub-ana"})
	want(t, "ana, signed in since", again.do("GET", "/api/me", nil, nil), http.StatusOK)
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana", Banned: true})
	w.pull()
	want(t, "ana, banned", again.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	if u, err := w.bySubject("sub-ana"); err != nil || !u.KipitidBanned {
		t.Errorf("ana's ban = %+v, %v", u, err)
	}
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana"})
	w.pull()
	want(t, "ana, ban lifted", w.signInFrom(&clienttest.User{Subject: "sub-ana"}).do("GET", "/api/me", nil, nil), http.StatusOK)

	// kipitid deletes Bo and is restored from a backup: the app takes a snapshot, which names Bo deleted.
	w.k.DeleteUser("sub-bo")
	w.k.NewEpoch()
	w.pull()
	want(t, "bo, deleted", bo.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	if _, err := w.bySubject("sub-bo"); err == nil {
		t.Error("bo is still here")
	}
	if _, err := w.bySubject("sub-ana"); err != nil {
		t.Errorf("ana: %v", err)
	}
}

// Signing out of one kipitid session (one browser, or another app there) ends only the sessions signed in from it,
// and those from before kipitchat kept which: the others stay.
func TestJourneyKipitidSignOutOneSession(t *testing.T) {
	t.Parallel()
	w := connected(t)
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana"})
	before := time.Now().Add(-time.Hour)
	phone := w.signInFrom(&clienttest.User{Subject: "sub-ana", SID: "sid-phone", AuthTime: before})
	laptop := w.signInFrom(&clienttest.User{Subject: "sub-ana", SID: "sid-laptop", AuthTime: before})
	older := w.signInFrom(&clienttest.User{Subject: "sub-ana", AuthTime: before})

	w.k.SignOut("sub-ana", "sid-phone")
	w.pull()
	want(t, "the phone", phone.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	want(t, "a session with no sid", older.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	want(t, "the laptop", laptop.do("GET", "/api/me", nil, nil), http.StatusOK)
}

// Connected, deleting the account leaves kipitchat: the person stays, kipitid's, and comes back as the same one.
func TestJourneyKipitidLeave(t *testing.T) {
	t.Parallel()
	w := connected(t)
	ana := w.signIn("sub-ana", "Ana")
	anaID := me(t, ana).ID
	want(t, "leave", ana.do("DELETE", "/api/me", map[string]string{"password": ""}, nil), http.StatusNoContent)
	want(t, "ana, gone", ana.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	if u, err := w.bySubject("sub-ana"); err != nil || u.Email != "" {
		t.Errorf("ana, left = %+v, %v", u, err)
	}
	if got := me(t, w.signInFrom(&clienttest.User{Subject: "sub-ana"})); got.ID != anaID {
		t.Errorf("back as %+v", got)
	}
}

// Leaving kipitchat leaves its communities but keeps a community's ban: back through kipitid, the banned can't join.
func TestJourneyKipitidLeaveKeepsBans(t *testing.T) {
	t.Parallel()
	w := connected(t)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	var c community
	want(t, "create", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &c), http.StatusCreated)
	i := newInvite(t, ana, c.ID, map[string]int{})
	joins(t, bo, i.Code)
	want(t, "ban", ana.do("PUT", "/api/communities/"+c.ID+"/bans/"+me(t, bo).ID, map[string]string{}, nil), http.StatusNoContent)
	want(t, "leave", bo.do("DELETE", "/api/me", map[string]string{"password": ""}, nil), http.StatusNoContent)
	bo = w.signInFrom(&clienttest.User{Subject: "sub-bo"})
	want(t, "join, banned", bo.do("POST", "/api/invites/"+i.Code, nil, nil), http.StatusForbidden, "banned_from_community")
}

// An owner leaving kipitchat, or deleted at kipitid, passes their community to its oldest member.
func TestJourneyKipitidOwnerGoes(t *testing.T) {
	t.Parallel()
	w := connected(t)
	ana, bo, cy := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo"), w.signIn("sub-cy", "Cy")
	var c community
	want(t, "create", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &c), http.StatusCreated)
	i := newInvite(t, ana, c.ID, map[string]int{})
	joins(t, bo, i.Code)
	joins(t, cy, i.Code)

	want(t, "ana leaves", ana.do("DELETE", "/api/me", map[string]string{"password": ""}, nil), http.StatusNoContent)
	want(t, "bo's", bo.do("GET", "/api/communities/"+c.ID, nil, &c), http.StatusOK)
	if c.Role != "owner" {
		t.Errorf("bo's community = %+v", c)
	}
	w.k.DeleteUser("sub-bo")
	w.pull()
	want(t, "cy's", cy.do("GET", "/api/communities/"+c.ID, nil, &c), http.StatusOK)
	if c.Role != "owner" || c.OwnerID != me(t, cy).ID {
		t.Errorf("cy's community = %+v", c)
	}
}

// An account made before kipitchat knew kipitid links on a sign-in there with its password, taking kipitid's profile;
// one held while kipitid signs the person out everywhere links nothing.
func TestJourneyKipitidLink(t *testing.T) {
	t.Parallel()
	alone := newTestApp(t)
	admin := alone.setUp(t)
	cyID := me(t, alone.join(t, admin, "cy@kipitchat.test", "Cy")).ID
	k := clienttest.NewKipitid(t, "kipitchat", oidcSecret)
	k.SetUser(kipitid.User{Subject: "sub-cy", Name: "Cy K"})
	w := connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))
	w.pull()

	// at is when Cy signed in at kipitid; zero for kipitid not saying.
	held := func(at time.Time) *client {
		k.SignIn(&clienttest.User{Subject: "sub-cy", Email: "cy@kipitchat.test", Name: "Cy", AuthTime: at})
		b := w.app.browser(t)
		if at := b.visit(kipitid.StartPath); at.String() != appURL+"/link-account" {
			t.Fatalf("cy landed on %s", at)
		}
		return b
	}
	b := held(time.Now().Add(-time.Minute))
	k.SignOutEverywhere("sub-cy")
	w.pull()
	want(t, "link, signed out everywhere", b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, nil),
		http.StatusUnauthorized, "sign_in_revoked")
	if ids, _ := w.app.st.ListIdentities(context.Background(), cyID); len(ids) != 0 {
		t.Errorf("cy linked anyway: %+v", ids)
	}

	b = held(time.Time{})
	var linked user
	want(t, "link", b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, &linked), http.StatusOK)
	if linked.ID != cyID {
		t.Errorf("linked as %+v", linked)
	}
	if got := me(t, b); got.Name != "Cy K" {
		t.Errorf("cy, linked = %+v", got)
	}
}

// A database kipitid's sync wrote runs connected to kipitid only: without it, its bans and deletions would stop
// reaching kipitchat.
func TestKipitidDatabaseNeedsKipitid(t *testing.T) {
	t.Parallel()
	w := connected(t)
	w.signIn("sub-ana", "Ana")
	w.pull()
	other := clienttest.New(t, "kipitchat", oidcSecret)
	for name, set := range map[string]func(*config.Config){"no provider": func(*config.Config) {}, "another provider": withOIDC(other, false)} {
		cfg := config.Config{SetupToken: setupToken, AppURL: appURL}
		set(&cfg)
		if _, err := wire(t.Context(), cfg, w.app.st, &fakePush{}, quiet); err == nil || !strings.Contains(err.Error(), "kipitid") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
