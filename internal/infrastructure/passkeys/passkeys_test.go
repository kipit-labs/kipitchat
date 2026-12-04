package passkeys

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/infrastructure/passkeys/passkeystest"
	"github.com/kipit-labs/kipitid/accounts"
)

const origin = "https://id.example.com"

func register(t *testing.T, p *Passkeys, a *passkeystest.Authenticator, u accounts.Account, existing []accounts.Passkey) accounts.Passkey {
	t.Helper()
	opts, state, err := p.BeginRegistration(u, existing)
	if err != nil {
		t.Fatal(err)
	}
	res, err := a.Create(opts)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := p.FinishRegistration(u, existing, state, res)
	if err != nil {
		t.Fatal(err)
	}
	pk.ID = "pk-" + pk.CredentialID[:4]
	return pk
}

// login runs a sign-in ceremony with a: by any passkey of the site for userID "", else by one of passkeys.
func login(t *testing.T, p *Passkeys, a *passkeystest.Authenticator, userID string, passkeys []accounts.Passkey,
	find func(string, string) ([]accounts.Passkey, error)) (accounts.Passkey, error) {
	t.Helper()
	opts, state, err := p.BeginLogin(userID, passkeys)
	if err != nil {
		t.Fatal(err)
	}
	res, err := a.Get(opts)
	if err != nil {
		t.Fatal(err)
	}
	return p.FinishLogin(state, res, find)
}

func TestCeremonies(t *testing.T) {
	p, err := New(origin + "/")
	if err != nil {
		t.Fatal(err)
	}
	ana := accounts.Account{ID: "01ANA", Email: "ana@example.com", Name: "Ana"}
	phone := &passkeystest.Authenticator{Origin: origin, Synced: true}
	key := &passkeystest.Authenticator{Origin: origin}

	first := register(t, p, phone, ana, nil)
	if first.UserID != ana.ID || first.CredentialID == "" || len(first.Credential) == 0 || !first.Synced || first.AMR() != "swk" {
		t.Fatalf("passkey = %+v", first)
	}
	second := register(t, p, key, ana, []accounts.Passkey{first})
	if second.Synced || second.AMR() != "hwk" {
		t.Errorf("a hardware key = %+v", second)
	}
	// The options ask for a discoverable key the device verifies its holder for, and not one Ana has already.
	opts, _, _ := p.BeginRegistration(ana, []accounts.Passkey{first})
	var o struct {
		PublicKey struct {
			RP                     struct{ ID string }
			AuthenticatorSelection struct{ ResidentKey, UserVerification string }
			ExcludeCredentials     []struct{ ID string }
		}
	}
	if err := json.Unmarshal(opts, &o); err != nil || o.PublicKey.RP.ID != "id.example.com" ||
		o.PublicKey.AuthenticatorSelection.ResidentKey != "required" || o.PublicKey.AuthenticatorSelection.UserVerification != "required" ||
		len(o.PublicKey.ExcludeCredentials) != 1 || o.PublicKey.ExcludeCredentials[0].ID != first.CredentialID {
		t.Errorf("registration options = %s", opts)
	}

	stored := map[string]accounts.Passkey{first.CredentialID: first, second.CredentialID: second}
	find := func(credentialID, userID string) ([]accounts.Passkey, error) {
		if p, ok := stored[credentialID]; !ok || p.UserID != userID {
			return nil, accounts.ErrNotFound
		}
		return []accounts.Passkey{first, second}, nil
	}
	used, err := login(t, p, phone, "", nil, find)
	if err != nil || used.ID != first.ID || string(used.Credential) == string(first.Credential) {
		t.Fatalf("discoverable sign-in: %+v, %v", used, err)
	}
	if used, err := login(t, p, key, ana.ID, []accounts.Passkey{first, second}, find); err != nil || used.ID != second.ID {
		t.Fatalf("second factor: %+v, %v", used, err)
	}
	_, err = login(t, p, phone, "", nil, func(string, string) ([]accounts.Passkey, error) { return nil, accounts.ErrNotFound })
	if !errors.Is(err, accounts.ErrInvalid) {
		t.Errorf("an unknown passkey: %v", err)
	}

	// Another site's page can't use the challenge, nor can a state be replayed with another answer.
	evil := &passkeystest.Authenticator{Origin: "https://evil.example.com"}
	_, state, _ := p.BeginRegistration(ana, nil)
	opts, _, _ = p.BeginRegistration(ana, nil)
	if res, _ := evil.Create(opts); res != nil {
		if _, err := p.FinishRegistration(ana, nil, state, res); !errors.Is(err, accounts.ErrInvalid) {
			t.Errorf("another origin's registration: %v", err)
		}
	}
	if _, err := p.FinishRegistration(ana, nil, state, []byte("{}")); !errors.Is(err, accounts.ErrInvalid) {
		t.Errorf("a malformed response: %v", err)
	}
	if _, err := p.FinishLogin([]byte("{"), nil, find); err == nil {
		t.Error("a broken state passed")
	}
}

// A signature counter that doesn't move forward means two devices hold the key: refused.
func TestClonedPasskey(t *testing.T) {
	p, err := New(origin + "/")
	if err != nil {
		t.Fatal(err)
	}
	ana := accounts.Account{ID: "01ANA", Email: "ana@example.com"}
	key := &passkeystest.Authenticator{Origin: origin}
	pk := register(t, p, key, ana, nil)
	clone := key.Clone()
	find := func(string, string) ([]accounts.Passkey, error) { return []accounts.Passkey{pk}, nil }
	used, err := login(t, p, key, "", nil, find)
	if err != nil {
		t.Fatal(err)
	}
	pk = used
	if _, err = login(t, p, clone, "", nil, find); !errors.Is(err, accounts.ErrPasskeyCloned) {
		t.Errorf("the clone: %v", err)
	}
}

func TestNeedsADomain(t *testing.T) {
	for _, u := range []string{"http://localhost:8080", "https://id.example.com"} {
		if _, err := New(u); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
	if _, err := New("http://192.168.1.10:8080"); err == nil || !strings.Contains(err.Error(), "domain name") {
		t.Errorf("an IP address: %v", err)
	}
}

// A broken record or ceremony state is an error, never a ceremony.
func TestBrokenInput(t *testing.T) {
	p, err := New(origin)
	if err != nil {
		t.Fatal(err)
	}
	u := accounts.Account{ID: "u1", Email: "ana@b.c"}
	broken := []accounts.Passkey{{ID: "p1", Credential: []byte("{")}}
	find := func(string, string) ([]accounts.Passkey, error) { return nil, nil }
	for name, err := range map[string]error{
		"url":                          func() error { _, err := New("http://%zz"); return err }(),
		"record, registering":          func() error { _, _, err := p.BeginRegistration(u, broken); return err }(),
		"record, signing in":           func() error { _, _, err := p.BeginLogin(u.ID, broken); return err }(),
		"state, registering":           func() error { _, err := p.FinishRegistration(u, nil, []byte("{"), nil); return err }(),
		"state, signing in":            func() error { _, err := p.FinishLogin([]byte("{"), nil, find); return err }(),
		"record, finishing a register": func() error { return finishRegistration(t, p, u, broken) }(),
		// The test authenticator, too, refuses what it can't read.
		"options to create": func() error { _, err := (&passkeystest.Authenticator{}).Create([]byte("{")); return err }(),
		"options to get":    func() error { _, err := (&passkeystest.Authenticator{}).Get([]byte("{")); return err }(),
		"no passkey to get": func() error { _, err := (&passkeystest.Authenticator{}).Get([]byte(`{"publicKey":{}}`)); return err }(),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// finishRegistration answers a registration ceremony of u's, then finishes it with existing as the stored passkeys.
func finishRegistration(t *testing.T, p *Passkeys, u accounts.Account, existing []accounts.Passkey) error {
	t.Helper()
	options, state, err := p.BeginRegistration(u, nil)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := (&passkeystest.Authenticator{Origin: origin}).Create(options)
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.FinishRegistration(u, existing, state, answer)
	return err
}
