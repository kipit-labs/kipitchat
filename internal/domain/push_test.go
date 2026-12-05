package domain

import "testing"

func TestValidPushEndpoint(t *testing.T) {
	for ep, want := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/abc":                true,
		"https://updates.push.services.mozilla.com/wpush/v2/abc": true,
		"https://web.push.apple.com/QGx":                         true,
		"https://wns2-par02p.notify.windows.com/w/?token=abc":    true,
		"http://fcm.googleapis.com/fcm/send/abc":                 false,
		"https://fcm.googleapis.com:8443/fcm/send/abc":           false,
		"https://evil.com/fcm.googleapis.com":                    false,
		"https://push.apple.com.evil.com/x":                      false,
		"https://evilpush.apple.com/x":                           false,
		"https://user@fcm.googleapis.com/x":                      false,
		"https://169.254.169.254/latest/meta-data":               false,
		"not a url": false,
	} {
		if ValidPushEndpoint(ep) != want {
			t.Errorf("%s: want %v", ep, want)
		}
	}
}

func TestValidPushKeys(t *testing.T) {
	const key, auth = "BHfIbkedHn47s1CV319c69Z74GWJ-uuIGSAxJVysVVsf2hv4TlAxw9YDqGaPmOHyOgf7GFxR0ZuagoyIKJgAmL0", "AAECAwQFBgcICQoLDA0ODw"
	for _, c := range []struct {
		key, auth string
		want      bool
	}{
		{key, auth, true},
		{"BAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8gISIjJCUmJygpKissLS4vMDEyMzQ1Njc4OTo7PD0-P0A", auth, false}, // off the curve
		{key, auth + "==", true}, // some browsers pad
		{"BAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8gISIjJCUmJygpKissLS4vMDEyMzQ1Njc4OTo7PD0-Pw", auth, false},  // 64 bytes
		{"AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8gISIjJCUmJygpKissLS4vMDEyMzQ1Njc4OTo7PD0-P0A", auth, false}, // not uncompressed
		{key, "AAECAwQFBgcICQoLDA0O", false}, // 15 bytes
		{"BNcR", "tBHI", false},
		{"!!", auth, false},
		{key, "", false},
	} {
		if ValidPushKeys(c.key, c.auth) != c.want {
			t.Errorf("%q, %q: want %v", c.key, c.auth, c.want)
		}
	}
}
