package push

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// vapidSetting holds the VAPID key pair, made on first use.
const vapidSetting = "webpush"

// storedVAPID is the setting: the private key sealed with Secrets when there are some, else plain.
type storedVAPID struct {
	PublicKey  string `json:"publicKey"`
	PrivateKey string `json:"privateKey,omitempty"`
	Sealed     string `json:"sealed,omitempty"`
}

// errVAPID is a stored key pair that can't be used. A new one would silently cut every browser subscribed with the
// old: it's an error to fix (the secret key, a restore), logged loudly, and no push goes out meanwhile.
var errVAPID = errors.New("the stored Web Push keys can't be used: pushes are off until they are fixed")

// keys are the VAPID keys, made and stored on first use; a plain private key gets sealed once there are Secrets.
func (s *Service) keys(ctx context.Context) (domain.VAPID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vapid != nil {
		return *s.vapid, nil
	}
	raw, err := s.Settings.Setting(ctx, vapidSetting)
	if err != nil {
		return domain.VAPID{}, err
	}
	var v domain.VAPID
	if raw == "" {
		if v, err = s.Sender.NewVAPID(); err == nil {
			err = s.store(ctx, v)
		}
	} else {
		var wasSealed bool
		if v, wasSealed, err = s.open(raw); err == nil && s.Secrets != nil && !wasSealed {
			err = s.store(ctx, v) // sealed from now on
		}
	}
	if err != nil {
		s.Log.Error("web push keys", "err", err)
		return domain.VAPID{}, err
	}
	s.vapid = &v
	return v, nil
}

// open reads the stored keys, opening the private key if it was sealed.
func (s *Service) open(raw string) (v domain.VAPID, wasSealed bool, err error) {
	var st storedVAPID
	if json.Unmarshal([]byte(raw), &st) != nil || st.PublicKey == "" || (st.PrivateKey == "") == (st.Sealed == "") {
		return v, false, errVAPID
	}
	if st.Sealed == "" {
		return domain.VAPID{PublicKey: st.PublicKey, PrivateKey: st.PrivateKey}, false, nil
	}
	if s.Secrets == nil {
		return v, true, errors.Join(errVAPID, errors.New("its private key is sealed, and KIPITCHAT_SECRET_KEY isn't set"))
	}
	b, err := base64.RawStdEncoding.DecodeString(st.Sealed)
	if err == nil {
		b, err = s.Secrets.Open(b)
	}
	if err != nil {
		return v, true, errors.Join(errVAPID, errors.New("its private key doesn't open with KIPITCHAT_SECRET_KEY"), err)
	}
	return domain.VAPID{PublicKey: st.PublicKey, PrivateKey: string(b)}, true, nil
}

// store keeps v, its private key sealed when there are Secrets.
func (s *Service) store(ctx context.Context, v domain.VAPID) error {
	st := storedVAPID{PublicKey: v.PublicKey, PrivateKey: v.PrivateKey}
	if s.Secrets != nil {
		b, err := s.Secrets.Seal([]byte(v.PrivateKey))
		if err != nil {
			return err
		}
		st.PrivateKey, st.Sealed = "", base64.RawStdEncoding.EncodeToString(b)
	}
	b, _ := json.Marshal(st)
	return s.Settings.SetSetting(ctx, vapidSetting, string(b))
}
