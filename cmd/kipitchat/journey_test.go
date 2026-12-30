package main

// End-to-end journeys: the real wire() over HTTP on a real SQLite database, the way the browser uses the API.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sqlite"
)

const setupToken = "setup-token"

type testApp struct {
	url string
	// wait returns once the emails under way are sent.
	wait func()
	st   *sqlite.Store
	db   string // the database's file, "" once restarted
	// sync pulls kipitid's changes now, nil when not connected to it.
	sync func(context.Context) error
	// pushes are the pushes sent, instead of reaching push services.
	pushes *fakePush
	// dataDir holds the pictures; sweep removes those gone now.
	dataDir string
	sweep   func(context.Context) error
}

// fakePush records the pushes the app sends instead of reaching push services; gone endpoints answer as unsubscribed.
type fakePush struct {
	mu   sync.Mutex
	sent []pushed
	gone map[string]bool
}

type pushed struct {
	endpoint string
	domain.PushMessage
}

func (f *fakePush) NewVAPID() (domain.VAPID, error) {
	return domain.VAPID{PublicKey: "BPublicKey", PrivateKey: "private"}, nil
}

func (f *fakePush) Send(_ context.Context, _ domain.VAPID, _ string, s domain.PushSubscription, m domain.PushMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gone[s.Endpoint] {
		return domain.ErrPushGone
	}
	f.sent = append(f.sent, pushed{s.Endpoint, m})
	return nil
}

// sentPushes waits for the pushes under way and returns those sent since the last call, by endpoint.
func (a *testApp) sentPushes() []pushed {
	a.wait()
	a.pushes.mu.Lock()
	defer a.pushes.mu.Unlock()
	out := a.pushes.sent
	a.pushes.sent = nil
	slices.SortFunc(out, func(x, y pushed) int { return strings.Compare(x.endpoint, y.endpoint) })
	return out
}

// newTestApp serves wire() on a fresh database.
func newTestApp(t *testing.T) *testApp {
	t.Helper()
	return newTestAppWith(t, func(*config.Config) {})
}

// newTestAppWith is newTestApp with set changing the config.
func newTestAppWith(t *testing.T, set func(*config.Config)) *testApp {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kipitchat.db")
	st, err := sqlite.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	a := serveStore(t, st, t.TempDir(), set)
	a.db = path
	return a
}

// restarted serves a's database again, with set changing the config.
func (a *testApp) restarted(t *testing.T, set func(*config.Config)) *testApp {
	t.Helper()
	return serveStore(t, a.st, a.dataDir, set)
}

func serveStore(t *testing.T, st *sqlite.Store, dataDir string, set func(*config.Config)) *testApp {
	t.Helper()
	cfg := config.Config{DataDir: dataDir, SetupToken: setupToken, AppURL: "http://kipitchat.test", SecretKey: "journey secret key", MaxFile: 1 << 20, AdminMFA: true}
	set(&cfg)
	pushes := &fakePush{gone: map[string]bool{}}
	w, err := wire(t.Context(), cfg, st, pushes, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(w.handler)
	t.Cleanup(srv.Close)
	return &testApp{url: srv.URL, wait: w.wait, st: st, sync: w.sync, pushes: pushes, dataDir: dataDir, sweep: w.sweep}
}

// client is one browser: it keeps its session cookie.
type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func (a *testApp) client(t *testing.T) *client {
	jar, _ := cookiejar.New(nil)
	// Links to the app's own URL (http://kipitchat.test), where a sign-in provider sends the browser back, reach the
	// test server too.
	addr := strings.TrimPrefix(a.url, "http://")
	return &client{t: t, base: a.url, http: &http.Client{Jar: jar, Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, to string) (net.Conn, error) {
			if to == "kipitchat.test:80" {
				to = addr
			}
			return (&net.Dialer{}).DialContext(ctx, network, to)
		}}}}
}

type response struct {
	status int
	body   []byte
	header http.Header
}

func (r response) String() string { return string(r.body) }

// code is the error code of an error response.
func (r response) code() string {
	var e struct{ Code string }
	_ = json.Unmarshal(r.body, &e)
	return e.Code
}

// do sends body (JSON-encoded unless a string) and decodes a 2xx answer into out.
func (c *client) do(method, path string, body, out any) response {
	c.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			c.t.Fatal(err)
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, c.base+path, rd)
	if err != nil {
		c.t.Fatal(err)
	}
	if rd != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	r := response{status: res.StatusCode, body: raw, header: res.Header}
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatalf("%s %s: decode %v: %s", method, path, err, raw)
		}
	}
	return r
}

// want fails the test unless r has status (and, for an error, code).
func want(t *testing.T, what string, r response, status int, code ...string) {
	t.Helper()
	if r.status != status || len(code) > 0 && r.code() != code[0] {
		t.Fatalf("%s: %d %s, want %d %v", what, r.status, r, status, code)
	}
}

const password = "correct horse battery"

// setUp creates the first admin and returns their signed-in client.
func (a *testApp) setUp(t *testing.T) *client {
	t.Helper()
	admin := a.client(t)
	want(t, "setup", admin.do("POST", "/api/auth/setup",
		map[string]string{"setupToken": setupToken, "email": "admin@kipitchat.test", "name": "Admin", "password": password}, nil), http.StatusCreated)
	secondFactor(t, admin)
	return admin
}

// secondFactor turns an authenticator app on for c's account, which passes as the session's second factor: the admin
// routes need one within 15 minutes. It returns a recovery code.
func secondFactor(t *testing.T, c *client) string {
	t.Helper()
	var setup struct{ Secret string }
	want(t, "authenticator app", c.do("POST", "/api/me/totp", map[string]string{"password": password}, &setup), http.StatusOK)
	var on struct{ RecoveryCodes []string }
	want(t, "its first code", c.do("PUT", "/api/me/totp", map[string]string{"code": accounts.TOTPCode(setup.Secret, time.Now())}, &on),
		http.StatusOK)
	return on.RecoveryCodes[0]
}

// invite has admin invite email and returns the invite's token.
func invite(t *testing.T, admin *client, email string) (id, token string) {
	t.Helper()
	var inv struct{ ID, Link string }
	want(t, "invite", admin.do("POST", "/api/admin/invites", map[string]string{"email": email}, &inv), http.StatusCreated)
	_, token, ok := strings.Cut(inv.Link, "token=")
	if !ok || !strings.HasPrefix(inv.Link, "http://kipitchat.test/") {
		t.Fatalf("invite link %q", inv.Link)
	}
	return inv.ID, token
}

// join invites email and accepts the invite in a new client.
func (a *testApp) join(t *testing.T, admin *client, email, name string) *client {
	t.Helper()
	_, token := invite(t, admin, email)
	c := a.client(t)
	want(t, "accept invite", c.do("POST", "/api/invites/accept", map[string]string{"token": token, "name": name, "password": password}, nil), http.StatusCreated)
	return c
}

type user struct {
	ID, Email, Name, Language string
	Groups                    []string
}

func (u user) admin() bool { return slices.Contains(u.Groups, "admin") }

// A fresh instance needs the setup token for its first admin, who then
// invites people; invites work once, can be revoked, and sessions end on
// sign-out.
func TestJourneyAccounts(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	anon := app.client(t)

	var state struct {
		SetupRequired bool
		User          *user
	}
	anon.do("GET", "/api/auth/state", nil, &state)
	if !state.SetupRequired || state.User != nil {
		t.Fatalf("fresh state = %+v", state)
	}
	want(t, "setup with a wrong token", anon.do("POST", "/api/auth/setup",
		map[string]string{"setupToken": "guess", "email": "x@kipitchat.test", "name": "X", "password": password}, nil), http.StatusUnauthorized, "wrong_setup_token")

	admin := app.setUp(t)
	want(t, "second setup", anon.do("POST", "/api/auth/setup",
		map[string]string{"setupToken": setupToken, "email": "x@kipitchat.test", "name": "X", "password": password}, nil), http.StatusBadRequest, "setup_done")
	admin.do("GET", "/api/auth/state", nil, &state)
	if state.SetupRequired || state.User == nil || !state.User.admin() {
		t.Fatalf("admin state = %+v", state)
	}

	// An invite works once.
	_, token := invite(t, admin, "ana@kipitchat.test")
	ana := app.client(t)
	want(t, "short password", ana.do("POST", "/api/invites/accept", map[string]string{"token": token, "name": "Ana", "password": "short"}, nil),
		http.StatusBadRequest, "password_too_short")
	want(t, "accept", ana.do("POST", "/api/invites/accept", map[string]string{"token": token, "name": "Ana", "password": password}, nil), http.StatusCreated)
	want(t, "accept twice", app.client(t).do("POST", "/api/invites/accept", map[string]string{"token": token, "name": "Eve", "password": password}, nil),
		http.StatusBadRequest, "invalid_invite")

	var me user
	ana.do("GET", "/api/me", nil, &me)
	if me.Email != "ana@kipitchat.test" || me.Name != "Ana" || me.admin() {
		t.Fatalf("me = %+v", me)
	}
	want(t, "profile", ana.do("PATCH", "/api/me", map[string]string{"name": "Ana B", "language": "fr"}, &me), http.StatusOK)
	if me.Name != "Ana B" || me.Language != "fr" {
		t.Errorf("profile = %+v", me)
	}
	want(t, "a language kipitchat doesn't speak", ana.do("PATCH", "/api/me", map[string]string{"language": "de"}, nil),
		http.StatusBadRequest, "invalid_language")
	want(t, "invite as a member", ana.do("POST", "/api/admin/invites", map[string]string{"email": "bo@kipitchat.test"}, nil), http.StatusForbidden, "admin_only")

	// A revoked invite no longer lets anyone in.
	id, token := invite(t, admin, "bo@kipitchat.test")
	var pending []struct{ ID, Email string }
	admin.do("GET", "/api/admin/invites", nil, &pending)
	if len(pending) != 1 || pending[0].ID != id {
		t.Fatalf("pending invites = %+v", pending)
	}
	want(t, "revoke", admin.do("DELETE", "/api/admin/invites/"+id, nil, nil), http.StatusNoContent)
	want(t, "accept revoked", app.client(t).do("POST", "/api/invites/accept", map[string]string{"token": token, "name": "Bo", "password": password}, nil),
		http.StatusBadRequest, "invalid_invite")

	// Sign out, then back in.
	want(t, "logout", ana.do("POST", "/api/auth/logout", nil, nil), http.StatusNoContent)
	want(t, "me signed out", ana.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	want(t, "wrong password", ana.do("POST", "/api/auth/login", map[string]string{"email": "ana@kipitchat.test", "password": "not the password"}, nil),
		http.StatusUnauthorized, "invalid_credentials")
	want(t, "login", ana.do("POST", "/api/auth/login", map[string]string{"email": "ANA@kipitchat.test", "password": password}, nil), http.StatusOK)
	want(t, "me", ana.do("GET", "/api/me", nil, &me), http.StatusOK)
	if me.Language != "fr" {
		t.Errorf("profile lost across sessions: %+v", me)
	}
}

// Sign-up is by invite only unless the hoster turns registration on; then
// anyone signs up once the admin exists, and invites still work.
func TestJourneyRegistration(t *testing.T) {
	t.Parallel()
	body := map[string]string{"email": "zoe@kipitchat.test", "name": "Zoé", "password": password}
	var state struct{ RegistrationOpen bool }

	closed := newTestApp(t)
	closed.setUp(t)
	anon := closed.client(t)
	anon.do("GET", "/api/auth/state", nil, &state)
	if state.RegistrationOpen {
		t.Errorf("registration open by default")
	}
	want(t, "register, invite only", anon.do("POST", "/api/auth/register", body, nil), http.StatusForbidden, "registration_closed")

	open := newTestAppWith(t, func(c *config.Config) { c.RegistrationEnabled = true })
	zoe := open.client(t)
	want(t, "register before setup", zoe.do("POST", "/api/auth/register", body, nil), http.StatusForbidden, "registration_closed")
	admin := open.setUp(t)
	zoe.do("GET", "/api/auth/state", nil, &state)
	if !state.RegistrationOpen {
		t.Errorf("registration closed with it on")
	}
	want(t, "register", zoe.do("POST", "/api/auth/register", body, nil), http.StatusCreated)
	var me user
	want(t, "me", zoe.do("GET", "/api/me", nil, &me), http.StatusOK)
	if me.Email != "zoe@kipitchat.test" || me.Name != "Zoé" || me.admin() {
		t.Errorf("me = %+v", me)
	}
	want(t, "register twice", open.client(t).do("POST", "/api/auth/register", body, nil), http.StatusConflict, "email_taken")
	open.join(t, admin, "ana@kipitchat.test", "Ana")
}
