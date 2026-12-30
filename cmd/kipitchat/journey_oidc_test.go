package main

// Signing in with kipitid: the client module against an in-process OpenID Connect provider (clienttest), through
// the real wire(). The client module's own journey runs it against kipitid itself.

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitchat/internal/config"
)

const (
	appURL     = "http://kipitchat.test"
	oidcSecret = "chat-secret-0123456789abcdef"
)

// withOIDC signs people in at idp; localOff turns passwords off.
func withOIDC(idp *clienttest.Provider, localOff bool) func(*config.Config) {
	return func(c *config.Config) {
		c.OIDCIssuer, c.OIDCClientID, c.OIDCClientSecret, c.LocalLoginOff = idp.URL, idp.ClientID, idp.ClientSecret, localOff
	}
}

// browser is a client on the app's own URL, where the provider sends it back.
func (a *testApp) browser(t *testing.T) *client {
	c := a.client(t)
	c.base = appURL
	return c
}

// visit GETs u (a path of the app, or a URL), following redirects through the provider, and returns where it landed.
func (c *client) visit(u string) *url.URL {
	c.t.Helper()
	if strings.HasPrefix(u, "/") {
		u = c.base + u
	}
	res, err := c.http.Get(u)
	if err != nil {
		c.t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, res.Body)
	_ = res.Body.Close()
	return res.Request.URL
}

// Next to passwords, people sign in at the provider: their first sign-in makes their account, later ones find it by
// subject, its groups make them admin or not each time, and signing out signs out there too. An email of an account
// made here signs no one in by itself: the provider doesn't verify emails (journey_oidc_link_test.go links it).
func TestJourneyOIDC(t *testing.T) {
	t.Parallel()
	idp := clienttest.New(t, "kipitchat", oidcSecret)
	app := newTestAppWith(t, withOIDC(idp, false))
	admin := app.setUp(t)

	var state struct {
		OIDC     string
		LocalOff bool
	}
	app.client(t).do("GET", "/api/auth/state", nil, &state)
	if state.LocalOff || !strings.HasPrefix(state.OIDC, "http://127.0.0.1:") {
		t.Errorf("state = %+v", state)
	}

	ana := clienttest.User{Subject: "sub-ana", Email: "ana@kipitchat.test", Name: "Ana"}
	idp.SignIn(&ana)
	b := app.browser(t)
	if at := b.visit(kipitid.StartPath + "?next=/settings"); at.String() != appURL+"/settings" {
		t.Fatalf("landed on %s", at)
	}
	var me user
	r := b.do("GET", "/api/me", nil, &me)
	want(t, "me", r, http.StatusOK)
	if strings.Contains(r.String(), "sub-ana") {
		t.Errorf("shows a subject that isn't kipitid's: %s", r)
	}
	if me.Email != "ana@kipitchat.test" || me.Name != "Ana" || me.admin() {
		t.Fatalf("me = %+v", me)
	}
	want(t, "no password", b.do("POST", "/api/auth/login", map[string]string{"email": "ana@kipitchat.test", "password": ""}, nil),
		http.StatusUnauthorized, "invalid_credentials")

	// kipitid makes her admin of the app: her next sign-in, in another browser, says so, on the same account.
	ana.Groups, ana.Email = []string{"kipitchat:admin"}, "ana.new@kipitchat.test"
	phone := app.browser(t)
	phone.visit(kipitid.StartPath)
	var again user
	want(t, "me on the phone", phone.do("GET", "/api/me", nil, &again), http.StatusOK)
	if again.ID != me.ID || !again.admin() {
		t.Errorf("signed in again as %+v", again)
	}
	var members []user
	want(t, "members", admin.do("GET", "/api/admin/users", nil, &members), http.StatusOK)
	if len(members) != 2 {
		t.Errorf("members = %+v", members)
	}

	// Signing out ends the app's session, then the provider's.
	var out struct{ Redirect string }
	want(t, "sign out", b.do("POST", "/api/auth/logout", nil, &out), http.StatusOK)
	want(t, "me, signed out", b.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	if at := b.visit(out.Redirect); at.String() != appURL+"/" || idp.SignedIn() != nil {
		t.Errorf("signed out to %s, at the provider %+v", at, idp.SignedIn())
	}
	want(t, "the phone still in", phone.do("GET", "/api/me", nil, nil), http.StatusOK)
	want(t, "a password sign-out", admin.do("POST", "/api/auth/logout", nil, nil), http.StatusNoContent)

	idp.SignIn(&clienttest.User{Subject: "sub-eve", Email: "Admin@kipitchat.test", Name: "Eve"})
	eve := app.browser(t)
	if at := eve.visit(kipitid.StartPath); at.String() != appURL+"/link-account" {
		t.Errorf("an email of an account made here: landed on %s", at)
	}
	want(t, "eve, not linked", eve.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
}

// With local login off, the provider is the only way in: no setup token, its admins (past its second factor) are the
// app's, and the server serves no password, passkey sign-in or invite routes.
func TestJourneyOIDCOnly(t *testing.T) {
	t.Parallel()
	idp := clienttest.New(t, "kipitchat", oidcSecret)
	app := newTestAppWith(t, withOIDC(idp, true))
	anon := app.client(t)
	var state struct{ SetupRequired, LocalOff, RegistrationOpen, Passkeys bool }
	anon.do("GET", "/api/auth/state", nil, &state)
	if state.SetupRequired || !state.LocalOff || state.RegistrationOpen || state.Passkeys {
		t.Errorf("state = %+v", state)
	}
	want(t, "setup", anon.do("POST", "/api/auth/setup",
		map[string]string{"setupToken": setupToken, "email": "x@kipitchat.test", "name": "X", "password": password}, nil), http.StatusUnauthorized, "signed_out")

	idp.SignIn(&clienttest.User{Subject: "sub-admin", Email: "admin@kipitchat.test", Groups: []string{"admin"}, AMR: []string{"pwd", "mfa"}})
	admin := app.browser(t)
	admin.visit(kipitid.StartPath)
	want(t, "members", admin.do("GET", "/api/admin/users", nil, nil), http.StatusOK)
	want(t, "invite", admin.do("POST", "/api/admin/invites", map[string]string{"email": "bo@kipitchat.test"}, nil), http.StatusNotFound, "not_found")
	want(t, "login", anon.do("POST", "/api/auth/login", map[string]string{"email": "admin@kipitchat.test", "password": password}, nil),
		http.StatusUnauthorized, "signed_out")
	want(t, "passkey", anon.do("POST", "/api/auth/passkey/options", nil, nil), http.StatusUnauthorized, "signed_out")
}
