package main

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/infrastructure/passkeys/passkeystest"
)

type passkeyPrompt struct {
	Ceremony string
	Options  json.RawMessage
}

// passkeySignIn signs c in with key's passkey alone, no email.
func passkeySignIn(t *testing.T, c *client, key *passkeystest.Authenticator) response {
	t.Helper()
	var p passkeyPrompt
	want(t, "begin sign-in", c.do("POST", "/api/auth/passkey/options", map[string]string{}, &p), http.StatusOK)
	answer, err := key.Get(p.Options)
	if err != nil {
		t.Fatal(err)
	}
	return c.do("POST", "/api/auth/passkey", map[string]any{"ceremony": p.Ceremony, "credential": json.RawMessage(answer)}, nil)
}

// Ana adds a passkey on her phone with her password, then signs in with it alone on a fresh browser; once she leaves,
// it signs no one in.
func TestJourneyPasskeys(t *testing.T) {
	app := newTestApp(t)
	admin := app.setUp(t)
	ana := app.join(t, admin, "ana@kipitchat.test", "Ana")

	var p passkeyPrompt
	want(t, "begin", ana.do("POST", "/api/me/passkeys/options", map[string]string{"password": password}, &p), http.StatusOK)
	key := &passkeystest.Authenticator{Origin: "http://kipitchat.test"}
	answer, err := key.Create(p.Options)
	if err != nil {
		t.Fatal(err)
	}
	var added struct{ ID, Name string }
	want(t, "add", ana.do("POST", "/api/me/passkeys", map[string]any{"ceremony": p.Ceremony, "name": "iPhone", "credential": json.RawMessage(answer)}, &added),
		http.StatusCreated)

	fresh := app.client(t)
	var me user
	if r := passkeySignIn(t, fresh, key); r.status != http.StatusOK || json.Unmarshal(r.body, &me) != nil || me.Email != "ana@kipitchat.test" {
		t.Fatalf("passkey sign-in: %d %s", r.status, r)
	}
	var sessions []signedIn
	want(t, "her sessions", fresh.do("GET", "/api/me/sessions", nil, &sessions), http.StatusOK)
	if len(sessions) != 2 {
		t.Errorf("sessions = %+v", sessions)
	}
	var mfa struct {
		Passkeys []struct{ Name, LastUsedAt string }
	}
	want(t, "her passkeys", fresh.do("GET", "/api/me/mfa", nil, &mfa), http.StatusOK)
	if len(mfa.Passkeys) != 1 || mfa.Passkeys[0].Name != "iPhone" || mfa.Passkeys[0].LastUsedAt == "" {
		t.Errorf("passkeys = %+v", mfa.Passkeys)
	}

	want(t, "she leaves", fresh.do("DELETE", "/api/me", map[string]string{"password": password}, nil), http.StatusNoContent)
	want(t, "her passkey after", passkeySignIn(t, app.client(t), key), http.StatusBadRequest, "passkey_refused")
}
