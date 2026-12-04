// Package webauthn runs passkey ceremonies with go-webauthn.
package passkeys

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

// Passkeys is the relying party: kipitchat at its public URL. Passkeys are bound to its host name, so one made at
// id.example.com only signs in there.
type Passkeys struct {
	w *webauthn.WebAuthn
}

var _ accounts.WebAuthn = (*Passkeys)(nil)

// New is the relying party of appURL (KIPITCHAT_APP_URL). It fails for a host passkeys can't be bound to, such as an
// IP address.
func New(appURL string) (*Passkeys, error) {
	u, err := url.Parse(appURL)
	if err != nil {
		return nil, err
	}
	w, err := webauthn.New(&webauthn.Config{
		RPID: u.Hostname(), RPDisplayName: "kipitchat", RPOrigins: []string{u.Scheme + "://" + u.Host},
	})
	if err != nil {
		return nil, fmt.Errorf("passkeys need KIPITCHAT_APP_URL at a domain name (or localhost): %w", err)
	}
	return &Passkeys{w: w}, nil
}

// user adapts an account and its passkeys to the library.
type user struct {
	id, name, display string
	creds             []webauthn.Credential
}

func (u user) WebAuthnID() []byte                         { return []byte(u.id) }
func (u user) WebAuthnName() string                       { return u.name }
func (u user) WebAuthnDisplayName() string                { return u.display }
func (u user) WebAuthnCredentials() []webauthn.Credential { return u.creds }

func newUser(id string, ps []accounts.Passkey) (user, error) {
	u := user{id: id}
	for _, p := range ps {
		var c webauthn.Credential
		if err := json.Unmarshal(p.Credential, &c); err != nil {
			return user{}, fmt.Errorf("passkey %s: %w", p.ID, err)
		}
		u.creds = append(u.creds, c)
	}
	return u, nil
}

func credentialID(id []byte) string { return base64.RawURLEncoding.EncodeToString(id) }

// The device must check who holds it (PIN, fingerprint, face): a passkey is then a second factor on its own.
var verified = protocol.VerificationRequired

func (p *Passkeys) BeginRegistration(du accounts.Account, existing []accounts.Passkey) (json.RawMessage, []byte, error) {
	u, err := newUser(du.ID, existing)
	if err != nil {
		return nil, nil, err
	}
	u.name, u.display = du.Email, du.Name
	if u.display == "" {
		u.display = du.Email
	}
	options, session, err := p.w.BeginRegistration(u,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			RequireResidentKey: protocol.ResidentKeyRequired(), // discoverable: it signs in without an email
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			UserVerification:   verified,
		}),
		webauthn.WithExclusions(webauthn.Credentials(u.creds).CredentialDescriptors()),
	)
	return ceremony(options, session, err)
}

func (p *Passkeys) FinishRegistration(du accounts.Account, existing []accounts.Passkey, state, response []byte) (accounts.Passkey, error) {
	var session webauthn.SessionData
	if err := json.Unmarshal(state, &session); err != nil {
		return accounts.Passkey{}, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return accounts.Passkey{}, fmt.Errorf("%w: %w", accounts.ErrInvalid, err)
	}
	u, err := newUser(du.ID, existing)
	if err != nil {
		return accounts.Passkey{}, err
	}
	cred, err := p.w.CreateCredential(u, session, parsed)
	if err != nil {
		return accounts.Passkey{}, fmt.Errorf("%w: %w", accounts.ErrInvalid, err)
	}
	record, err := json.Marshal(cred)
	return accounts.Passkey{UserID: du.ID, CredentialID: credentialID(cred.ID), Credential: record, Synced: cred.Flags.BackupEligible}, err
}

func (p *Passkeys) BeginLogin(userID string, passkeys []accounts.Passkey) (json.RawMessage, []byte, error) {
	if userID == "" {
		return ceremony(p.w.BeginDiscoverableLogin(webauthn.WithUserVerification(verified)))
	}
	u, err := newUser(userID, passkeys)
	if err != nil {
		return nil, nil, err
	}
	return ceremony(p.w.BeginLogin(u, webauthn.WithUserVerification(verified)))
}

func (p *Passkeys) FinishLogin(state, response []byte, find func(credentialID, userID string) ([]accounts.Passkey, error)) (accounts.Passkey, error) {
	var session webauthn.SessionData
	if err := json.Unmarshal(state, &session); err != nil {
		return accounts.Passkey{}, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		return accounts.Passkey{}, fmt.Errorf("%w: %w", accounts.ErrInvalid, err)
	}
	var stored []accounts.Passkey
	lookup := func(rawID, userHandle []byte) (webauthn.User, error) {
		if stored, err = find(credentialID(rawID), string(userHandle)); err != nil {
			return nil, err
		}
		return newUser(string(userHandle), stored)
	}
	var cred *webauthn.Credential
	if len(session.UserID) == 0 {
		_, cred, err = p.w.ValidatePasskeyLogin(lookup, session, parsed)
	} else {
		var u webauthn.User
		if u, err = lookup(parsed.RawID, session.UserID); err == nil {
			cred, err = p.w.ValidateLogin(u, session, parsed)
		}
	}
	if err != nil {
		return accounts.Passkey{}, fmt.Errorf("%w: %w", accounts.ErrInvalid, err)
	}
	for _, s := range stored {
		if s.CredentialID != credentialID(cred.ID) {
			continue
		}
		// The library flags it without failing.
		if cred.Authenticator.CloneWarning {
			return s, accounts.ErrPasskeyCloned
		}
		s.Credential, err = json.Marshal(cred)
		return s, err
	}
	return accounts.Passkey{}, errors.New("the passkey that signed is not the account's")
}

// ceremony is what a Begin returns: the browser's options and the session to keep, as JSON.
func ceremony[T any](options T, session *webauthn.SessionData, err error) (json.RawMessage, []byte, error) {
	if err != nil {
		return nil, nil, err
	}
	o, err := json.Marshal(options)
	if err != nil {
		return nil, nil, err
	}
	s, err := json.Marshal(session)
	return o, s, err
}
