package http

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountstest"
	"github.com/kipit-labs/kipitid/accounts/passkeys"
	"github.com/kipit-labs/kipitid/accounts/security"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/pictures"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitchat/internal/usecase/channels"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
	"github.com/kipit-labs/kipitchat/internal/usecase/directs"
	"github.com/kipit-labs/kipitchat/internal/usecase/gifs"
	"github.com/kipit-labs/kipitchat/internal/usecase/messages"
	"github.com/kipit-labs/kipitchat/internal/usecase/users"
)

// web is the web app the test APIs serve at /; none but in home_test.go.
var web fs.FS

func newAPI(t *testing.T) *API {
	t.Helper()
	return newAPIWith(t, func(*config.Config) {})
}

// wired are a test API's store and accounts service, for the helpers making accounts without the routes.
type wired struct {
	st  *sqlite.Store
	acc *accounts.Service[domain.User]
}

var apis sync.Map // *API → wired

// newAPIWith is newAPI with set changing the config.
func newAPIWith(t *testing.T, set func(*config.Config)) *API {
	t.Helper()
	st, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "kipitchat.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	cfg := config.Config{SetupToken: "setup", AppURL: "http://example.com"}
	set(&cfg)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	pk, err := passkeys.New(cfg.AppURL, "kipitchat")
	if err != nil {
		t.Fatal(err)
	}
	opts := accounts.Options[domain.User]{Account: func(u *domain.User) *accounts.Account { return &u.Account },
		Hasher: security.NewBcryptHasher(4), Log: log, NewID: ids.New, Name: "kipitchat", SetupToken: cfg.SetupToken,
		AppURL: cfg.AppURL, Registration: cfg.RegistrationEnabled, LocalOff: cfg.LocalLoginOff, Passkeys: pk}
	if cfg.OIDCIssuer != "" {
		opts.Home = &accounts.Provider{Name: "kipitid", Issuer: cfg.OIDCIssuer}
	}
	acc := accounts.New[domain.User](st, opts)
	if err := acc.InitAuth(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(acc.Wait)
	cs := communities.NewService(st)
	gs := gifs.NewService(nil, log)
	ds := directs.NewService(st)
	ms := messages.NewService(st, st, st, cs, ds, gs, pictures.Dir(t.TempDir()), st, 1<<20)
	hub := ws.New(ws.Options{Audience: cs.Audience, Log: log,
		Authenticate: func(ctx context.Context, token string) (string, string, string, error) {
			u, _, err := acc.CheckSession(ctx, token)
			return u.Name, u.Picture, u.AvatarID, err
		},
		Typing: ms.Typing})
	a := New(Services{Accounts: acc, Users: users.NewService(st, false), Communities: cs, Channels: channels.NewService(st, cs),
		Directs: ds, Messages: ms, Hub: hub, GIFs: gs, Web: web}, cfg, log)
	apis.Store(a, wired{st, acc})
	return a
}

// member makes an account with email and name, as an invite would, and returns its session cookie.
func member(t *testing.T, a *API, email, name string) string {
	t.Helper()
	v, _ := apis.Load(a)
	w := v.(wired)
	u, err := w.st.CreateUser(context.Background(), domain.User{Account: accounts.Account{Email: email, Name: name, PasswordHash: "unused"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := accounts.WithClient(context.Background(), accounts.Client{IP: "192.0.2.1"})
	token, err := w.acc.NewSession(ctx, u.ID, []string{"pwd"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return token
}

const sessionCookie = "kipitchat_session"

// do sends a request as from http://example.com (httptest's host).
func do(a *API, method, path, body, cookie, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}

func code(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var e apiError
	_ = json.Unmarshal(w.Body.Bytes(), &e)
	return e.Code
}

func session(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie {
			return c.Value
		}
	}
	t.Fatalf("no session cookie: %d %s", w.Code, w.Body)
	return ""
}

func TestSameOrigin(t *testing.T) {
	a := newAPI(t)
	login := `{"email":"a@b.c","password":"whatever12"}`
	if w := do(a, "POST", "/api/auth/login", login, "", "https://evil.example"); w.Code != http.StatusForbidden || code(t, w) != "cross_origin" {
		t.Fatalf("cross-origin POST: %d %s", w.Code, w.Body)
	}
	if w := do(a, "POST", "/api/auth/login", login, "", "http://example.com"); w.Code == http.StatusForbidden {
		t.Fatalf("same-origin POST refused: %s", w.Body)
	}
	if w := do(a, "POST", "/api/auth/login", login, "", ""); w.Code == http.StatusForbidden {
		t.Fatalf("POST without Origin refused: %s", w.Body)
	}
	if w := do(a, "GET", "/api/health", "", "", "https://evil.example"); w.Code != http.StatusNoContent {
		t.Fatalf("cross-origin GET: %d", w.Code)
	}
}

func TestAuth(t *testing.T) {
	a := newAPI(t)
	for _, route := range []string{"GET /api/me", "GET /api/nope"} {
		method, path, _ := strings.Cut(route, " ")
		if w := do(a, method, path, "", "", ""); w.Code != http.StatusUnauthorized || code(t, w) != "signed_out" {
			t.Errorf("%s signed out: %d %s", route, w.Code, w.Body)
		}
	}
	if w := do(a, "GET", "/api/me", "", "forged", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("forged session: %d", w.Code)
	}

	w := do(a, "POST", "/api/auth/setup", `{"setupToken":"setup","email":"admin@b.c","name":"Admin","password":"correct horse"}`, "", "")
	if w.Code != http.StatusCreated {
		t.Fatalf("setup: %d %s", w.Code, w.Body)
	}
	admin := session(t, w)
	if w := do(a, "GET", "/api/me", "", admin, ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"groups":["admin"]`) {
		t.Fatalf("me: %d %s", w.Code, w.Body)
	}
	accountstest.NoSecrets(t, domain.User{Account: accounts.Account{ID: "u", Email: "a@b.c", PasswordHash: "$2a$hash", TOTPSecret: "sealed"}})

	ana := member(t, a, "ana@b.c", "Ana")
	if w := do(a, "PATCH", "/api/me", `{"language":"de"}`, ana, ""); w.Code != http.StatusBadRequest || code(t, w) != "invalid_language" {
		t.Fatalf("bad language: %d %s", w.Code, w.Body)
	}
	if w := do(a, "PATCH", "/api/me", `{"bogus":1}`, ana, ""); code(t, w) != "invalid_body" {
		t.Fatalf("unknown field: %d %s", w.Code, w.Body)
	}
	if w := do(a, "PATCH", "/api/me", `{"name":"Fred","language":"fr"}`, ana, ""); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"name":"Fred"`) || !strings.Contains(w.Body.String(), `"language":"fr"`) {
		t.Fatalf("update me: %d %s", w.Code, w.Body)
	}
}

// TestErrorCodesTranslated checks every error code of kipitchat's own has a message in each web catalog. The accounts module's (accounts.Codes, accountshttp.Codes) and the provider's sign-in's (client.Codes) are
// the @kipit-labs/accounts package's to translate.
func TestErrorCodesTranslated(t *testing.T) {
	for _, lang := range []string{"en", "fr"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "src", "locales", lang+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var cat struct{ Errors map[string]string }
		if err := json.Unmarshal(raw, &cat); err != nil {
			t.Fatalf("%s.json: %v", lang, err)
		}
		for _, c := range slices.Concat(domain.Codes, apiCodes) {
			if cat.Errors[c] == "" {
				t.Errorf("%s.json: missing errors.%s", lang, c)
			}
		}
	}
}

func TestRealIP(t *testing.T) {
	cluster := []netip.Prefix{netip.MustParsePrefix("10.42.0.0/16")}
	tests := []struct {
		name    string
		header  string
		remote  string
		headers map[string][]string
		want    string
	}{
		{"no header configured keeps the socket", "", "1.2.3.4:5", map[string][]string{"CF-Connecting-IP": {"6.6.6.6"}}, "1.2.3.4:5"},
		{"trusted proxy's header", "CF-Connecting-IP", "10.42.0.5:1234", map[string][]string{"CF-Connecting-IP": {"1.1.1.1"}}, "1.1.1.1"},
		{"untrusted peer cannot pick its IP", "CF-Connecting-IP", "8.8.8.8:1234", map[string][]string{"CF-Connecting-IP": {"1.1.1.1"}}, "8.8.8.8:1234"},
		{"invalid header keeps the socket", "CF-Connecting-IP", "10.42.0.5:1234", map[string][]string{"CF-Connecting-IP": {"nope"}}, "10.42.0.5:1234"},
		{"repeated single-value header rejected", "X-Real-IP", "10.42.0.5:1234", map[string][]string{"X-Real-IP": {"1.1.1.1", "2.2.2.2"}}, "10.42.0.5:1234"},
		{"forwarded-for takes the hop before the proxies", "X-Forwarded-For", "10.42.0.5:1234",
			map[string][]string{"X-Forwarded-For": {"6.6.6.6, 1.1.1.1, 10.42.0.9"}}, "1.1.1.1"},
		{"forwarded-for with only proxies", "X-Forwarded-For", "10.42.0.5:1234",
			map[string][]string{"X-Forwarded-For": {"10.42.0.8"}}, "10.42.0.5:1234"},
		{"forwarded-for with garbage", "X-Forwarded-For", "10.42.0.5:1234",
			map[string][]string{"X-Forwarded-For": {"1.1.1.1, junk"}}, "10.42.0.5:1234"},
		{"IPv4-mapped peer is trusted", "CF-Connecting-IP", "[::ffff:10.42.0.5]:1234", map[string][]string{"CF-Connecting-IP": {"1.1.1.1"}}, "1.1.1.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = tt.remote
			for k, vs := range tt.headers {
				for _, v := range vs {
					r.Header.Add(k, v)
				}
			}
			var got string
			RealIP(tt.header, cluster)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got = r.RemoteAddr
			})).ServeHTTP(httptest.NewRecorder(), r)
			if got != tt.want {
				t.Errorf("RemoteAddr = %q, want %q", got, tt.want)
			}
		})
	}
}
