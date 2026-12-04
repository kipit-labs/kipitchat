package http

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitchat/internal/config"
)

// oidcServer serves the API signing in at a fake provider; localOff turns passwords off, set changes the config more.
func oidcServer(t *testing.T, localOff bool, set ...func(*config.Config)) (*httptest.Server, *API, *clienttest.Provider) {
	t.Helper()
	idp := clienttest.New(t, "kipitchat", "chat-secret")
	var a *API
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { a.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	srv.URL = strings.Replace(srv.URL, "127.0.0.1", "localhost", 1) // a host name, for passkeys
	a = newAPIWith(t, func(c *config.Config) {
		c.AppURL, c.OIDCIssuer, c.OIDCClientID, c.OIDCClientSecret, c.LocalLoginOff = srv.URL, idp.URL, "kipitchat", "chat-secret", localOff
		for _, f := range set {
			f(c)
		}
	})
	return srv, a, idp
}

// browse GETs u in a browser following redirects, and returns where it landed.
func browse(t *testing.T, b *http.Client, u string) *url.URL {
	t.Helper()
	res, err := b.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, res.Body)
	_ = res.Body.Close()
	return res.Request.URL
}

func newBrowser() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar}
}

func call(t *testing.T, b *http.Client, method, u, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, u, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := b.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(raw)
}

// The provider's sign-in starts a session, admin by its groups; signing out answers where to sign out there too.
func TestOIDCSignIn(t *testing.T) {
	srv, _, idp := oidcServer(t, false)
	idp.SignIn(&clienttest.User{Subject: "sub-ana", Email: "ana@b.c", Name: "Ana", Groups: []string{"kipitchat:admin"}})
	b := newBrowser()
	if at := browse(t, b, srv.URL+client.StartPath+"?next=/history"); at.Path != "/history" {
		t.Fatalf("landed on %s", at)
	}
	status, body := call(t, b, "GET", srv.URL+"/api/me", "")
	var me struct {
		Email  string
		Groups []string
	}
	if _ = json.Unmarshal([]byte(body), &me); status != http.StatusOK || me.Email != "ana@b.c" || !slices.Contains(me.Groups, "admin") {
		t.Fatalf("me: %d %s", status, body)
	}

	status, body = call(t, b, "POST", srv.URL+"/api/auth/logout", "")
	var out struct{ Redirect string }
	if _ = json.Unmarshal([]byte(body), &out); status != http.StatusOK || !strings.HasPrefix(out.Redirect, idp.URL+"/end_session?") {
		t.Fatalf("logout: %d %s", status, body)
	}
	if status, _ := call(t, b, "GET", srv.URL+"/api/me", ""); status != http.StatusUnauthorized {
		t.Errorf("signed out of the app: %d", status)
	}
	if at := browse(t, b, out.Redirect); at.String() != srv.URL+"/" || idp.SignedIn() != nil || len(idp.SignedOut()) != 1 {
		t.Errorf("signed out to %s, at the provider %+v", at, idp.SignedIn())
	}
}

// A sign-in that fails lands on the sign-in page with its code, one to link on the link page; a password session
// signs out here only.
func TestOIDCSignInFails(t *testing.T) {
	srv, a, idp := oidcServer(t, false)
	if at := browse(t, newBrowser(), srv.URL+client.StartPath); at.Query().Get("external_error") != "oidc_refused" {
		t.Errorf("signed out at the provider: landed on %s", at)
	}
	admin := session(t, do(a, "POST", "/api/auth/setup", `{"setupToken":"setup","email":"admin@b.c","password":"correct horse"}`, "", ""))
	idp.SignIn(&clienttest.User{Subject: "sub-x", Email: "Admin@b.c"})
	if at := browse(t, newBrowser(), srv.URL+client.StartPath); at.Path != "/link-account" {
		t.Errorf("an email of an account made here: landed on %s", at)
	}
	if w := do(a, "POST", "/api/auth/logout", "", admin, ""); w.Code != http.StatusNoContent {
		t.Errorf("password session's logout: %d %s", w.Code, w.Body)
	}
}

// Local login off: the state says so, and the password routes aren't served, not only hidden.
func TestOIDCLocalLoginOff(t *testing.T) {
	_, a, _ := oidcServer(t, true)
	w := do(a, "GET", "/api/auth/state", "", "", "")
	var st struct {
		SetupRequired, LocalOff bool
		OIDC                    string
	}
	if _ = json.Unmarshal(w.Body.Bytes(), &st); st.SetupRequired || !st.LocalOff || !strings.HasPrefix(st.OIDC, "http://127.0.0.1:") {
		t.Errorf("state = %s", w.Body)
	}
	for path, body := range map[string]string{
		"/api/auth/login":           `{"email":"a@b.c","password":"correct horse"}`,
		"/api/auth/setup":           `{"setupToken":"setup","email":"a@b.c","password":"correct horse"}`,
		"/api/auth/password/forgot": `{"email":"a@b.c"}`,
	} {
		if w := do(a, "POST", path, body, "", ""); w.Code != http.StatusUnauthorized || code(t, w) != "signed_out" {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
	}
}

// Without a provider, its routes don't exist and the sign-in page offers none.
func TestOIDCOff(t *testing.T) {
	a := newAPI(t)
	if w := do(a, "GET", client.StartPath, "", "", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("start: %d", w.Code)
	}
	if w := do(a, "GET", "/api/auth/state", "", "", ""); strings.Contains(w.Body.String(), `"oidc"`) || strings.Contains(w.Body.String(), `"localOff"`) {
		t.Errorf("state = %s", w.Body)
	}
}

// Forged callbacks count against the browser's address like wrong passwords: a stranger can't make the app redeem
// bogus codes until the provider stops answering the app.
func TestOIDCCallbackLimited(t *testing.T) {
	srv, _, idp := oidcServer(t, false)
	idp.SignIn(&clienttest.User{Subject: "sub-ana", Email: "ana@b.c"})
	flow, _ := json.Marshal(map[string]string{"s": "forged", "n": "n", "v": strings.Repeat("v", 43), "r": "/"})
	u, _ := url.Parse(srv.URL)
	for i := range 10 {
		b, want := newBrowser(), "oidc_expired"
		if i%2 == 0 { // a sign-in cookie of their own, so the app redeems the code
			b.Jar.SetCookies(u, []*http.Cookie{{Name: "kipitid_flow", Value: base64.RawURLEncoding.EncodeToString(flow), Path: client.CallbackPath}})
			want = "oidc_refused"
		}
		at := browse(t, b, srv.URL+client.CallbackPath+"?"+url.Values{"state": {"forged"}, "code": {"bogus"}, "iss": {idp.URL}}.Encode())
		if got := at.Query().Get("external_error"); got != want {
			t.Fatalf("forged callback %d: %s, want %s", i, got, want)
		}
	}
	if at := browse(t, newBrowser(), srv.URL+client.StartPath); at.Query().Get("external_error") != "too_many_attempts" {
		t.Errorf("a sign-in after: landed on %s", at)
	}
}
