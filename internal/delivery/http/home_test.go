package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/config"
)

// built is a web app as built: index.html, and the home page by language and registration.
var built = fstest.MapFS{
	"index.html":        {Data: []byte("app")},
	"home.en.html":      {Data: []byte(`home en {{APP_URL}}/`)},
	"home.fr.html":      {Data: []byte(`home fr`)},
	"home.en.open.html": {Data: []byte(`home en open`)},
	"home.fr.open.html": {Data: []byte(`home fr open`)},
}

// newHome is an API past its setup serving files at /, and a member's session.
func newHome(t *testing.T, files fstest.MapFS, set func(*config.Config)) (*API, string) {
	t.Helper()
	web = files
	t.Cleanup(func() { web = nil })
	a := newAPIWith(t, set)
	return a, member(t, a, "ana@b.c", "Ana")
}

func isHome(w *httptest.ResponseRecorder, want string) bool {
	return w.Code == http.StatusOK && w.Body.String() == want && strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") &&
		w.Header().Get("Cache-Control") == "no-cache" && w.Header().Get("Vary") == "Cookie, Accept-Language"
}

func TestHomeOrApp(t *testing.T) {
	a, ana := newHome(t, built, func(*config.Config) {})
	const home = "home en http://example.com/"
	for name, tt := range map[string]struct{ path, session, want string }{
		"signed out":                {"/", "", home},
		"a session that never was":  {"/", "forged", home},
		"signed in":                 {"/", ana, "app"},
		"a failed provider sign-in": {"/?external_error=oidc_expired", "", "app"},
		"an unknown language":       {"/?lang=de", "", home},
		"signed in, a stray query":  {"/?utm=x", ana, "app"},
	} {
		if w := do(a, "GET", tt.path, "", tt.session, ""); !isHome(w, tt.want) {
			t.Errorf("%s: %d %q %v, want %q", name, w.Code, w.Body, w.Header(), tt.want)
		}
	}

	// Signed out since: an ended session gets the home page, not the app.
	if w := do(a, "POST", "/api/auth/logout", "", ana, ""); w.Code != http.StatusNoContent {
		t.Fatalf("sign out: %d", w.Code)
	}
	if w := do(a, "GET", "/", "", ana, ""); !isHome(w, home) {
		t.Errorf("an ended session: %d %q", w.Code, w.Body)
	}
}

// The app at / when it isn't built with a home page, and for the first admin's setup.
func TestHomeFallsBackToTheApp(t *testing.T) {
	a, _ := newHome(t, fstest.MapFS{"index.html": built["index.html"]}, func(*config.Config) {})
	if w := do(a, "GET", "/", "", "", ""); !isHome(w, "app") {
		t.Errorf("no home page: %d %q", w.Code, w.Body)
	}
	web = built
	if w := do(newAPI(t), "GET", "/", "", "", ""); !isHome(w, "app") {
		t.Errorf("before the setup: %d %q", w.Code, w.Body)
	}
}

// A database that doesn't answer leaves the app to say so.
func TestHomeWithoutADatabase(t *testing.T) {
	a, _ := newHome(t, built, func(*config.Config) {})
	v, _ := apis.Load(a)
	_ = v.(wired).st.Close()
	if w := do(a, "GET", "/", "", "", ""); !isHome(w, "app") {
		t.Errorf("%d %q", w.Code, w.Body)
	}
}

// The page offering an account is served only while one can be made.
func TestHomeRegistration(t *testing.T) {
	for name, tt := range map[string]struct {
		set  func(*config.Config)
		want string
	}{
		"open": {func(c *config.Config) { c.RegistrationEnabled = true }, "home en open"},
		"open, but the provider is the only way in": {func(c *config.Config) { c.RegistrationEnabled, c.LocalLoginOff = true, true },
			"home en http://example.com/"},
	} {
		a, _ := newHome(t, built, tt.set)
		if w := do(a, "GET", "/", "", "", ""); !isHome(w, tt.want) {
			t.Errorf("%s: %d %q, want %q", name, w.Code, w.Body, tt.want)
		}
	}
}

func TestHomeLanguage(t *testing.T) {
	a, _ := newHome(t, built, func(*config.Config) {})
	for _, tt := range []struct{ cookie, accept, want string }{
		{"", "", "home en"},
		{"", "fr-FR,fr;q=0.9,en;q=0.8", "home fr"},
		{"", "de-DE, EN;q=0.5, fr", "home en"},
		{"en", "fr-FR", "home en"},
		{"fr", "en-US", "home fr"},
		{"xx", "fr", "home fr"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Language", tt.accept)
		if tt.cookie != "" {
			r.AddCookie(&http.Cookie{Name: "lang", Value: tt.cookie})
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if !strings.HasPrefix(w.Body.String(), tt.want) {
			t.Errorf("cookie %q, Accept-Language %q: %q, want %q…", tt.cookie, tt.accept, w.Body, tt.want)
		}
	}

	w := do(a, "GET", "/?lang=fr", "", "", "")
	cs := w.Result().Cookies()
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" || len(cs) != 1 || cs[0].Name != "lang" || cs[0].Value != "fr" || cs[0].HttpOnly {
		t.Errorf("picking French: %d to %q, cookies %v", w.Code, w.Header().Get("Location"), cs)
	}
}

// Opening / uses the session as the API does: what the account page says of it keeps the browser's address.
func TestHomeKeepsTheSessionsAddress(t *testing.T) {
	a, ana := newHome(t, built, func(*config.Config) {})
	v, _ := apis.Load(a)
	st, ctx := v.(wired).st, context.Background()
	if err := st.TouchSession(ctx, accounts.HashToken(ana), time.Now().Add(-time.Hour), "192.0.2.9"); err != nil {
		t.Fatal(err)
	}
	do(a, "GET", "/", "", ana, "")
	if s, err := st.GetSession(ctx, accounts.HashToken(ana)); err != nil || s.IP != "192.0.2.1" { // httptest's
		t.Errorf("session = %+v, %v", s, err)
	}
}

func TestRobotsAndSitemap(t *testing.T) {
	get := func(h http.HandlerFunc) string {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest(http.MethodGet, "/", nil))
		return w.Body.String()
	}
	if body := get(Robots("https://chat.example")); !strings.Contains(body, "Sitemap: https://chat.example/sitemap.xml\n") {
		t.Errorf("robots.txt: %s", body)
	}
	if body := get(Sitemap("https://chat.example")); !strings.Contains(body, "<loc>https://chat.example/</loc>") {
		t.Errorf("sitemap.xml: %s", body)
	}
}
