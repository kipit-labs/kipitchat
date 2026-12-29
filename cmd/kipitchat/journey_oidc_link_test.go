package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts/passkeys/passkeystest"
	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"
)

// subjects are the provider's subjects account id is linked to.
func (a *testApp) subjects(t *testing.T, id string) []string {
	t.Helper()
	is, err := a.st.ListIdentities(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, i := range is {
		out = append(out, i.Subject)
	}
	return out
}

// Bo joined before kipitid. His first sign-in there with the same email links nothing by itself: he proves the account
// is his with its password, once, and from then on signs in at kipitid only, as the same account.
func TestJourneyOIDCLink(t *testing.T) {
	t.Parallel()
	idp := clienttest.New(t, "kipitchat", oidcSecret)
	app := newTestAppWith(t, withOIDC(idp, false))
	admin := app.setUp(t)
	bo := app.join(t, admin, "bo@kipitchat.test", "Bo")
	var before user
	want(t, "bo", bo.do("GET", "/api/me", nil, &before), http.StatusOK)

	idp.SignIn(&clienttest.User{Subject: "sub-bo", Email: "Bo@kipitchat.test", Name: "Bo at kipitid"})
	b := app.browser(t)
	if at := b.visit(kipitid.StartPath + "?next=/settings"); at.String() != appURL+"/link-account" {
		t.Fatalf("landed on %s", at)
	}
	want(t, "me, before linking", b.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	var pending struct{ Email string }
	want(t, "pending", b.do("GET", kipitid.LinkPath, nil, &pending), http.StatusOK)
	if !strings.EqualFold(pending.Email, "bo@kipitchat.test") {
		t.Errorf("pending = %+v", pending)
	}
	want(t, "another browser's", app.browser(t).do("GET", kipitid.LinkPath, nil, nil), http.StatusBadRequest, "link_expired")
	want(t, "a wrong password", b.do("POST", kipitid.LinkPath, map[string]string{"password": "not my password"}, nil),
		http.StatusUnauthorized, "invalid_credentials")
	var me user
	want(t, "link", b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, &me), http.StatusOK)
	if me.ID != before.ID || !slices.Equal(app.subjects(t, me.ID), []string{"sub-bo"}) {
		t.Fatalf("linked as %+v, want %s", me, before.ID)
	}
	want(t, "link again", b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, nil), http.StatusBadRequest, "link_expired")
	// His password session from before ended: whoever else had the password is out.
	want(t, "his old session", bo.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")

	// His password no longer signs in: the account is kipitid's now.
	want(t, "password sign-in", app.client(t).do("POST", "/api/auth/login", map[string]string{"email": "bo@kipitchat.test", "password": password}, nil),
		http.StatusUnauthorized, "invalid_credentials")
	want(t, "passkeys", b.do("POST", "/api/me/passkeys/options", map[string]string{"password": password}, nil), http.StatusForbidden, "at_provider")
	var st struct{ AtProvider bool }
	if want(t, "state", b.do("GET", "/api/auth/state", nil, &st), http.StatusOK); !st.AtProvider {
		t.Error("the state doesn't say the account signs in at kipitid")
	}

	// Signing out signs out of kipitid too; his next sign-in there finds his account at once.
	var out struct{ Redirect string }
	want(t, "sign out", b.do("POST", "/api/auth/logout", nil, &out), http.StatusOK)
	b.visit(out.Redirect)
	idp.SignIn(&clienttest.User{Subject: "sub-bo", Email: "bo@kipitchat.test"})
	phone := app.browser(t)
	if at := phone.visit(kipitid.StartPath + "?next=/settings"); at.String() != appURL+"/settings" {
		t.Fatalf("signed in again, landed on %s", at)
	}
	var again user
	want(t, "me again", phone.do("GET", "/api/me", nil, &again), http.StatusOK)
	if again.ID != before.ID {
		t.Errorf("signed in again as %+v", again)
	}
	want(t, "delete without his old password", phone.do("DELETE", "/api/me", map[string]string{"password": ""}, nil), http.StatusNoContent)
}

// A passkey of the account links it as its password does, with local login off too; not linking leaves the account
// as it was, and guesses at its password count against the address like failed sign-ins.
func TestJourneyOIDCLinkPasskey(t *testing.T) {
	t.Parallel()
	idp := clienttest.New(t, "kipitchat", oidcSecret)
	app := newTestAppWith(t, withOIDC(idp, false))
	admin := app.setUp(t)
	var p passkeyPrompt
	want(t, "begin", admin.do("POST", "/api/me/passkeys/options", map[string]string{"password": password}, &p), http.StatusOK)
	key := &passkeystest.Authenticator{Origin: appURL}
	answer, err := key.Create(p.Options)
	if err != nil {
		t.Fatal(err)
	}
	want(t, "add", admin.do("POST", "/api/me/passkeys", map[string]any{"ceremony": p.Ceremony, "name": "iPhone", "credential": json.RawMessage(answer)}, nil),
		http.StatusCreated)

	idp.SignIn(&clienttest.User{Subject: "sub-admin", Email: "admin@kipitchat.test", Groups: []string{"kipitchat:admin"}})
	b := app.browser(t)
	b.visit(kipitid.StartPath)
	want(t, "don't link", b.do("DELETE", kipitid.LinkPath, nil, nil), http.StatusNoContent)
	want(t, "pending after", b.do("GET", kipitid.LinkPath, nil, nil), http.StatusBadRequest, "link_expired")
	want(t, "the admin still in", admin.do("GET", "/api/admin/users", nil, nil), http.StatusOK)

	// With local login off, the passkey still links: it doesn't sign in.
	b = app.restarted(t, withOIDC(idp, true)).browser(t)
	b.visit(kipitid.StartPath)
	want(t, "pending, local login off", b.do("GET", kipitid.LinkPath, nil, nil), http.StatusOK)
	want(t, "begin linking", b.do("POST", kipitid.LinkPath+"/passkey/options", map[string]string{}, &p), http.StatusOK)
	if answer, err = key.Get(p.Options); err != nil {
		t.Fatal(err)
	}
	var me user
	want(t, "link with the passkey", b.do("POST", kipitid.LinkPath+"/passkey", map[string]any{"ceremony": p.Ceremony, "credential": json.RawMessage(answer)}, &me),
		http.StatusOK)
	if me.Email != "admin@kipitchat.test" || !slices.Equal(app.subjects(t, me.ID), []string{"sub-admin"}) || !me.admin() {
		t.Errorf("linked as %+v", me)
	}
	want(t, "the passkey after", passkeySignIn(t, app.client(t), key), http.StatusBadRequest, "passkey_refused")
}

// Guesses at the password of an account to link count against the address, the same limit as failed sign-ins: 4
// of them and 6 wrong passwords at sign-in, each for another email, reach it.
func TestJourneyOIDCLinkLimited(t *testing.T) {
	t.Parallel()
	idp := clienttest.New(t, "kipitchat", oidcSecret)
	app := newTestAppWith(t, withOIDC(idp, false))
	app.setUp(t)
	idp.SignIn(&clienttest.User{Subject: "sub-admin", Email: "admin@kipitchat.test"})
	b := app.browser(t)
	b.visit(kipitid.StartPath)
	for range 4 {
		want(t, "a guess", b.do("POST", kipitid.LinkPath, map[string]string{"password": "not my password"}, nil), http.StatusUnauthorized)
	}
	for i := range 6 {
		want(t, "a wrong password", b.do("POST", "/api/auth/login", map[string]string{"email": fmt.Sprintf("someone%d@kipitchat.test", i), "password": "a guess"}, nil),
			http.StatusUnauthorized)
	}
	want(t, "over the limit", b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, nil), http.StatusTooManyRequests, "too_many_attempts")
	want(t, "password sign-in", app.client(t).do("POST", "/api/auth/login", map[string]string{"email": "admin@kipitchat.test", "password": password}, nil),
		http.StatusTooManyRequests, "too_many_attempts")
}

// Turning local login off ends what passwords signed in: a session from before signs no one in, on a restart with
// KIPITCHAT_LOCAL_LOGIN=false.
func TestJourneyOIDCLocalOffEndsPasswordSessions(t *testing.T) {
	t.Parallel()
	idp := clienttest.New(t, "kipitchat", oidcSecret)
	app := newTestAppWith(t, withOIDC(idp, false))
	admin := app.setUp(t)
	want(t, "me", admin.do("GET", "/api/me", nil, nil), http.StatusOK)
	admin.base = app.restarted(t, withOIDC(idp, true)).url
	want(t, "me after the restart", admin.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
}
