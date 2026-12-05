package push

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
)

// fakeSecrets seals by prefixing a marker it checks on opening.
type fakeSecrets struct{}

func (fakeSecrets) Seal(p []byte) ([]byte, error) { return append([]byte("sealed:"), p...), nil }
func (fakeSecrets) Open(b []byte) ([]byte, error) {
	if !bytes.HasPrefix(b, []byte("sealed:")) {
		return nil, errors.New("not ours")
	}
	return b[len("sealed:"):], nil
}

// With a secret key, the private key is stored sealed: made so, or sealed on the first start with one. Keys that can't
// be used (corrupt, sealed without the secret key, sealed with another) are an error, logged, never silently made
// anew: that would cut every browser subscribed.
func TestVAPIDSealed(t *testing.T) {
	_, subs, sender, settings := newService(nil)
	service := func(secrets bool, logs io.Writer) *Service {
		o := Options{Subs: subs, Settings: settings, Sender: sender, Log: slog.New(slog.NewTextHandler(logs, nil))}
		if secrets {
			o.Secrets = fakeSecrets{}
		}
		return NewService(o)
	}
	if d, err := service(true, io.Discard).Devices(ctx, "ana"); err != nil || d.PublicKey != "pub" {
		t.Fatalf("devices = %+v, %v", d, err)
	}
	if v := settings.values[vapidSetting]; strings.Contains(v, "priv") || !strings.Contains(v, `"sealed"`) {
		t.Errorf("stored %s", v)
	}
	if v, err := service(true, io.Discard).keys(ctx); err != nil || v.PrivateKey != "priv" {
		t.Errorf("opened %+v, %v", v, err)
	}

	settings.values[vapidSetting] = `{"publicKey":"pub","privateKey":"priv"}` // from before the secret key
	if v, err := service(true, io.Discard).keys(ctx); err != nil || v.PrivateKey != "priv" || !strings.Contains(settings.values[vapidSetting], `"sealed"`) {
		t.Errorf("sealed on start: %+v, %v, stored %s", v, err, settings.values[vapidSetting])
	}
	if _, err := service(false, io.Discard).keys(ctx); !errors.Is(err, errVAPID) {
		t.Errorf("sealed, no secret key: %v", err)
	}
	for _, raw := range []string{`{"publicKey":"pub","sealed":"bm9wZQ"}`, `{"publicKey":"pub"}`, "garbage"} {
		settings.values[vapidSetting] = raw
		var logs strings.Builder
		s := service(true, &logs)
		if _, err := s.Devices(ctx, "ana"); !errors.Is(err, errVAPID) || !strings.Contains(logs.String(), "level=ERROR") {
			t.Errorf("%s: %v, logs %q", raw, err, logs.String())
		}
		if settings.values[vapidSetting] != raw || sender.made != 1 {
			t.Errorf("%s: keys made anew", raw)
		}
	}
}
