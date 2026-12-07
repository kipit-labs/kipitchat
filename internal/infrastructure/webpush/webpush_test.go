package webpush

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// RFC 8291 appendix A.
func TestEncryptVector(t *testing.T) {
	asPriv := must(ecdh.P256().NewPrivateKey(must(decode64("yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))))
	got, err := encrypt(asPriv, must(decode64("DGv6ra1nlYgDCS1FRnbzlw")),
		must(decode64("BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4")),
		must(decode64("BTBZMqHH6r4Tts7J_aSIgg")), []byte("When I grow up, I want to be a watermelon"))
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if b64.EncodeToString(got) != want {
		t.Fatalf("got  %s\nwant %s", b64.EncodeToString(got), want)
	}
}

func TestSend(t *testing.T) {
	s := Sender{}
	v := must(s.NewVAPID())
	ua := must(ecdh.P256().GenerateKey(nil))
	status := http.StatusCreated
	var req *http.Request
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, body = r, must(io.ReadAll(r.Body))
		w.Header().Set("Location", "/elsewhere")
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	s.Client = srv.Client()
	sub := domain.PushSubscription{Endpoint: srv.URL + "/push/abc", P256dh: b64.EncodeToString(ua.PublicKey().Bytes()), Auth: b64.EncodeToString([]byte("0123456789abcdef"))}
	m := domain.PushMessage{Title: "Ana in #general", Tag: "channel-1", TTL: 45 * time.Second}
	if err := s.Send(context.Background(), v, "https://chat.example", sub, m); err != nil {
		t.Fatal(err)
	}
	if req.Header.Get("Content-Encoding") != "aes128gcm" || req.Header.Get("Urgency") != "high" || req.Header.Get("TTL") != "45" {
		t.Errorf("headers: %v", req.Header)
	}
	// salt, record size, key id length, the sender's public key, then the record
	if len(body) < 16+4+1+65 || body[20] != 65 {
		t.Fatalf("body of %d bytes", len(body))
	}

	// The VAPID token: ES256, signed with the key the browser was given, for the push service's origin.
	token, k, ok := strings.Cut(strings.TrimPrefix(req.Header.Get("Authorization"), "vapid t="), ", k=")
	if !ok || k != v.PublicKey {
		t.Fatalf("authorization %q", req.Header.Get("Authorization"))
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token %q", token)
	}
	var head, claims map[string]any
	_ = json.Unmarshal(must(decode64(parts[0])), &head)
	_ = json.Unmarshal(must(decode64(parts[1])), &claims)
	if head["alg"] != "ES256" || claims["aud"] != srv.URL || claims["sub"] != "https://chat.example" {
		t.Errorf("header %v, claims %v", head, claims)
	}
	if exp := time.Unix(int64(claims["exp"].(float64)), 0); time.Until(exp) <= 0 || time.Until(exp) > 24*time.Hour {
		t.Errorf("exp %v", exp)
	}
	pub := must(ecdsa.ParseUncompressedPublicKey(elliptic.P256(), must(decode64(v.PublicKey))))
	sig := must(decode64(parts[2]))
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if len(sig) != 64 || !ecdsa.Verify(pub, digest[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Error("the token's signature doesn't verify")
	}

	for _, status = range []int{http.StatusGone, http.StatusForbidden} { // forbidden: subscribed with another key
		if err := s.Send(context.Background(), v, "https://chat.example", sub, m); !domain.IsKind(err, domain.ErrPushGone) {
			t.Fatalf("%d: %v", status, err)
		}
	}
	status = http.StatusBadRequest
	if err := s.Send(context.Background(), v, "https://chat.example", sub, m); err == nil || domain.IsKind(err, domain.ErrPushGone) {
		t.Fatalf("bad request: %v", err)
	}
	status = http.StatusTemporaryRedirect
	if err := s.Send(context.Background(), v, "https://chat.example", sub, m); err == nil || req.URL.Path != "/push/abc" {
		t.Fatalf("redirect followed to %s: %v", req.URL.Path, err)
	}
	// Broken keys, on either side, or no push service: an error, nothing sent.
	req = nil
	short := sub
	short.P256dh = b64.EncodeToString([]byte("not a point"))
	badAuth := sub
	badAuth.Auth = "!!"
	gone := sub
	srv2 := httptest.NewServer(http.NotFoundHandler())
	gone.Endpoint = srv2.URL
	srv2.Close()
	for name, c := range map[string]struct {
		v   domain.VAPID
		sub domain.PushSubscription
	}{
		"browser key":  {v, domain.PushSubscription{Endpoint: srv.URL, P256dh: "!!", Auth: "x"}},
		"not a point":  {v, short},
		"secret":       {v, badAuth},
		"our key":      {domain.VAPID{PublicKey: v.PublicKey, PrivateKey: "!!"}, sub},
		"our key size": {domain.VAPID{PublicKey: v.PublicKey, PrivateKey: b64.EncodeToString([]byte("short"))}, sub},
		"unreachable":  {v, gone},
	} {
		if err := s.Send(context.Background(), c.v, "https://chat.example", c.sub, m); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if req != nil {
		t.Error("sent with broken keys")
	}
}
