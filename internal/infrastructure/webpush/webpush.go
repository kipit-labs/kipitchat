// Package webpush sends Web Push notifications (RFC 8030): the payload is encrypted for the browser (RFC 8291), so
// the push service relaying it (Google, Mozilla, Apple, Microsoft) sees only its size and timing, and signed with
// the server's VAPID key (RFC 8292). From kipitfit (design.md: its Web Push code, unchanged).
package webpush

import (
	"bytes"
	"cmp"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// Sender sends pushes through Client (http.DefaultClient when nil).
type Sender struct{ Client *http.Client }

var _ domain.PushSender = Sender{}

var b64 = base64.RawURLEncoding

// decode64 accepts base64url with or without padding, as browsers vary.
func decode64(s string) ([]byte, error) {
	return b64.DecodeString(strings.TrimRight(s, "="))
}

func (Sender) NewVAPID() (domain.VAPID, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return domain.VAPID{}, err
	}
	priv, err := k.Bytes()
	if err != nil {
		return domain.VAPID{}, err
	}
	pub, err := k.PublicKey.Bytes()
	if err != nil {
		return domain.VAPID{}, err
	}
	return domain.VAPID{PublicKey: b64.EncodeToString(pub), PrivateKey: b64.EncodeToString(priv)}, nil
}

func (s Sender) Send(ctx context.Context, v domain.VAPID, subject string, sub domain.PushSubscription, m domain.PushMessage) error {
	payload, err := json.Marshal(m)
	if err != nil {
		return err
	}
	uaPub, err := decode64(sub.P256dh)
	if err != nil {
		return fmt.Errorf("browser key: %w", err)
	}
	auth, err := decode64(sub.Auth)
	if err != nil {
		return fmt.Errorf("browser secret: %w", err)
	}
	asPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	body, err := encrypt(asPriv, salt, uaPub, auth, payload)
	if err != nil {
		return err
	}
	token, err := vapidHeader(v, subject, sub.Endpoint, time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", token)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.Itoa(int(cmp.Or(m.TTL, time.Hour).Seconds()))) // a message an hour late is news no more
	req.Header.Set("Urgency", "high")                                            // a mention is worth it on time
	hc := http.DefaultClient
	if s.Client != nil {
		hc = s.Client
	}
	c := *hc
	// a push service answers, it doesn't send us on: a redirect is an error, not a request elsewhere with our token
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch {
	// 403: the subscription was made with another key (ours were lost and made anew), so it can never take a push of
	// ours. Forgotten like a gone one: the app subscribes the browser again with the new key when it next loads.
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone || res.StatusCode == http.StatusForbidden:
		return domain.ErrPushGone
	case res.StatusCode >= 300:
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("push service answered %d: %s", res.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}

// encrypt is RFC 8291's aes128gcm content encoding, in a single record.
func encrypt(asPriv *ecdh.PrivateKey, salt, uaPub, auth, plaintext []byte) ([]byte, error) {
	ua, err := ecdh.P256().NewPublicKey(uaPub)
	if err != nil {
		return nil, fmt.Errorf("browser key: %w", err)
	}
	secret, err := asPriv.ECDH(ua)
	if err != nil {
		return nil, err
	}
	asPub := asPriv.PublicKey().Bytes()
	prkKey, err := hkdf.Extract(sha256.New, secret, auth)
	if err != nil {
		return nil, err
	}
	ikm, err := hkdf.Expand(sha256.New, prkKey, "WebPush: info\x00"+string(uaPub)+string(asPub), 32)
	if err != nil {
		return nil, err
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	const recordSize = 4096
	header := make([]byte, 0, 16+4+1+len(asPub))
	header = append(header, salt...)
	header = binary.BigEndian.AppendUint32(header, recordSize)
	header = append(header, byte(len(asPub)))
	header = append(header, asPub...)
	padded := append(append([]byte{}, plaintext...), 2) // 2: last record, no padding
	return gcm.Seal(header, nonce, padded, nil), nil
}

// vapidHeader signs an ES256 token for the endpoint's push service (RFC 8292).
func vapidHeader(v domain.VAPID, subject, endpoint string, now time.Time) (string, error) {
	raw, err := decode64(v.PrivateKey)
	if err != nil {
		return "", fmt.Errorf("VAPID key: %w", err)
	}
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return "", fmt.Errorf("VAPID key: %w", err)
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": now.Add(12 * time.Hour).Unix(), "sub": subject})
	if err != nil {
		return "", err
	}
	signing := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
	digest := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64) // JWS wants r and s as two 32-byte big-endian numbers
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return "vapid t=" + signing + "." + b64.EncodeToString(sig) + ", k=" + v.PublicKey, nil
}
