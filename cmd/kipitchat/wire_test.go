package main

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/passkeys"
	"github.com/kipit-labs/kipitid/accounts/security"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/domain"
)

// Admins need a second factor for the admin pages: a server where none can be set up says so at start, as an error,
// and what to set. With local login off, the provider's second factor counts.
func TestNoSecondFactor(t *testing.T) {
	t.Parallel()
	pk, err := passkeys.New("https://chat.example.com", "kipitchat")
	if err != nil {
		t.Fatal(err)
	}
	sealer, err := security.NewSecrets("key")
	if err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		opts accounts.Options[domain.User]
		logs bool
	}{
		"neither":              {logs: true},
		"passkeys":             {opts: accounts.Options[domain.User]{Passkeys: pk}},
		"authenticator apps":   {opts: accounts.Options[domain.User]{Secrets: sealer}},
		"none needed":          {opts: accounts.Options[domain.User]{AdminMFAOptional: true}},
		"the provider's, only": {opts: accounts.Options[domain.User]{LocalOff: true}},
	} {
		var buf bytes.Buffer
		noSecondFactor(tt.opts, slog.New(slog.NewTextHandler(&buf, nil)))
		if logged := strings.Contains(buf.String(), "level=ERROR") && strings.Contains(buf.String(), "KIPITCHAT_SECRET_KEY"); logged != tt.logs {
			t.Errorf("%s: logged %q", name, buf.String())
		}
	}
}

// At an address passkeys can't use, the passkey routes aren't served, as when the accounts module is told they are
// off, rather than each answering passkeys_off.
func TestPasskeysOff(t *testing.T) {
	t.Parallel()
	app := newTestAppWith(t, func(c *config.Config) { c.AppURL = "http://192.168.1.10:8080" })
	want(t, "adding a passkey", app.setUp(t).do("POST", "/api/me/passkeys/options", map[string]string{}, nil), http.StatusNotFound)
}
