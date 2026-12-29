package main

import (
	"net/http"
	"testing"
	"time"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"
)

// An account kipitid made has no password and keeps its passkeys there. Deleting it needs a sign-in at kipitid in
// the last minutes: one from a kipitid session of an hour ago is refused until a fresh sign-in (prompt=login).
func TestJourneyOIDCAccount(t *testing.T) {
	t.Parallel()
	idp := clienttest.New(t, "kipitchat", oidcSecret)
	app := newTestAppWith(t, withOIDC(idp, false))
	app.setUp(t)

	ana := clienttest.User{Subject: "sub-ana", Email: "ana@kipitchat.test", Name: "Ana", AuthTime: time.Now().Add(-time.Hour)}
	idp.SignIn(&ana)
	b := app.browser(t)
	b.visit(kipitid.StartPath)
	var me user
	want(t, "me", b.do("GET", "/api/me", nil, &me), http.StatusOK)

	want(t, "add a passkey", b.do("POST", "/api/me/passkeys/options", map[string]string{"password": ""}, nil), http.StatusForbidden, "at_provider")

	want(t, "delete on an old sign-in", b.do("DELETE", "/api/me", map[string]string{"password": ""}, nil),
		http.StatusForbidden, "reauth_required")
	if at := b.visit(kipitid.StartPath + "?prompt=login&next=/me"); at.String() != appURL+"/me" {
		t.Fatalf("signed in again, landed on %s", at)
	}
	want(t, "delete after signing in again", b.do("DELETE", "/api/me", map[string]string{"password": ""}, nil), http.StatusNoContent)
	want(t, "me after", b.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)

	// She's gone: her next sign-in makes a new account.
	b.visit(kipitid.StartPath)
	var again user
	want(t, "me again", b.do("GET", "/api/me", nil, &again), http.StatusOK)
	if again.ID == me.ID {
		t.Errorf("same account after deleting it: %+v", again)
	}
}

// kipitid says admin only for a sign-in with a second factor: Ana's laptop, signed in with a password only, stays a
// member after her phone signs in as admin, and the phone's admin ends when kipitid stops saying so.
func TestJourneyOIDCSessionAdmin(t *testing.T) {
	t.Parallel()
	idp := clienttest.New(t, "kipitchat", oidcSecret)
	app := newTestAppWith(t, withOIDC(idp, false))
	app.setUp(t)

	ana := clienttest.User{Subject: "sub-ana", Email: "ana@kipitchat.test", Name: "Ana"}
	idp.SignIn(&ana)
	laptop := app.browser(t)
	laptop.visit(kipitid.StartPath)
	ana.Groups, ana.AMR = []string{"kipitchat:admin"}, []string{"pwd", "mfa"}
	phone := app.browser(t)
	phone.visit(kipitid.StartPath)

	want(t, "members on the phone", phone.do("GET", "/api/admin/users", nil, nil), http.StatusOK)
	want(t, "members on the laptop", laptop.do("GET", "/api/admin/users", nil, nil), http.StatusForbidden)
	var me user
	want(t, "me on the laptop", laptop.do("GET", "/api/me", nil, &me), http.StatusOK)
	if me.admin() {
		t.Errorf("laptop me = %+v", me)
	}

	// No longer admin at kipitid: her next sign-in anywhere ends the phone's admin too.
	ana.Groups = nil
	app.browser(t).visit(kipitid.StartPath)
	want(t, "members on the phone after", phone.do("GET", "/api/admin/users", nil, nil), http.StatusForbidden)
}
