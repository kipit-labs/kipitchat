// Package passkeystest is a software authenticator for tests: it answers the passkey options the app hands the
// browser the way navigator.credentials would, with "none" attestation and a P-256 key per passkey.
package passkeystest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"slices"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"
)

// Authenticator holds passkeys for one site, as a phone or a password manager would.
type Authenticator struct {
	// Origin is the page's, as the browser reports it (http://localhost:8080).
	Origin string
	// Synced makes the next passkeys backup eligible, as a password manager's are.
	Synced bool
	keys   []key
}

type key struct {
	id, user []byte
	rpID     string
	priv     *ecdsa.PrivateKey
	count    uint32
	synced   bool
}

var b64 = base64.RawURLEncoding

// options is the part of navigator.credentials' argument an authenticator reads.
type options struct {
	PublicKey struct {
		Challenge string `json:"challenge"`
		RP        struct {
			ID string `json:"id"`
		} `json:"rp"`
		RPID string `json:"rpId"`
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		AllowCredentials []struct {
			ID string `json:"id"`
		} `json:"allowCredentials"`
	} `json:"publicKey"`
}

// Clone is another device holding the same keys, their counters where they are now.
func (a *Authenticator) Clone() *Authenticator {
	c := *a
	c.keys = slices.Clone(a.keys)
	return &c
}

// Create makes a passkey for the registration options and returns the browser's response, as JSON.
func (a *Authenticator) Create(opts []byte) ([]byte, error) {
	var o options
	if err := json.Unmarshal(opts, &o); err != nil {
		return nil, err
	}
	user, err := b64.DecodeString(o.PublicKey.User.ID)
	if err != nil {
		return nil, err
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	k := key{id: make([]byte, 16), user: user, rpID: o.PublicKey.RP.ID, priv: priv, synced: a.Synced}
	_, _ = rand.Read(k.id)
	a.keys = append(a.keys, k)

	cose, err := webauthncbor.Marshal(webauthncose.EC2PublicKeyData{
		PublicKeyData: webauthncose.PublicKeyData{KeyType: int64(webauthncose.EllipticKey), Algorithm: int64(webauthncose.AlgES256)},
		Curve:         int64(webauthncose.P256), XCoord: priv.X.FillBytes(make([]byte, 32)), YCoord: priv.Y.FillBytes(make([]byte, 32)),
	})
	if err != nil {
		return nil, err
	}
	attested := append(make([]byte, 16), byte(len(k.id)>>8), byte(len(k.id))) // a zero AAGUID, then the ID's length
	attested = append(append(attested, k.id...), cose...)
	auth := k.authData(0x40) // AT: attested credential data follows
	attestation, err := webauthncbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": append(auth, attested...)})
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{
		"id": b64.EncodeToString(k.id), "rawId": b64.EncodeToString(k.id), "type": "public-key",
		"response": map[string]string{
			"clientDataJSON":    b64.EncodeToString(a.clientData("webauthn.create", o.PublicKey.Challenge)),
			"attestationObject": b64.EncodeToString(attestation),
		},
	})
}

// Get signs the sign-in options' challenge with the first passkey they allow, or any of the site's for a discoverable
// sign-in, and returns the browser's response, as JSON.
func (a *Authenticator) Get(opts []byte) ([]byte, error) {
	var o options
	if err := json.Unmarshal(opts, &o); err != nil {
		return nil, err
	}
	k := a.find(o.PublicKey.RPID, o.PublicKey.AllowCredentials)
	if k == nil {
		return nil, errors.New("no passkey for this site")
	}
	k.count++
	auth := k.authData(0)
	client := a.clientData("webauthn.get", o.PublicKey.Challenge)
	sum := sha256.Sum256(client)
	digest := sha256.Sum256(append(append([]byte{}, auth...), sum[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, k.priv, digest[:])
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{
		"id": b64.EncodeToString(k.id), "rawId": b64.EncodeToString(k.id), "type": "public-key",
		"response": map[string]string{
			"clientDataJSON":    b64.EncodeToString(client),
			"authenticatorData": b64.EncodeToString(auth),
			"signature":         b64.EncodeToString(sig),
			"userHandle":        b64.EncodeToString(k.user),
		},
	})
}

func (a *Authenticator) find(rpID string, allow []struct {
	ID string `json:"id"`
}) *key {
	for i := range a.keys {
		k := &a.keys[i]
		if k.rpID != rpID {
			continue
		}
		if len(allow) == 0 {
			return k
		}
		for _, c := range allow {
			if c.ID == b64.EncodeToString(k.id) {
				return k
			}
		}
	}
	return nil
}

// authData is the authenticator data: the site's hash, flags (user present and verified, plus extra) and the counter.
func (k *key) authData(extra byte) []byte {
	rp := sha256.Sum256([]byte(k.rpID))
	flags := 0x01 | 0x04 | extra
	if k.synced {
		flags |= 0x08 | 0x10 // backup eligible, backed up
	}
	return binary.BigEndian.AppendUint32(append(rp[:], flags), k.count)
}

func (a *Authenticator) clientData(typ, challenge string) []byte {
	b, _ := json.Marshal(map[string]any{"type": typ, "challenge": challenge, "origin": a.Origin, "crossOrigin": false})
	return b
}
