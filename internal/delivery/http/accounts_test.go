package http

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/domain"
)

// A provider's sign-in with the email of an account made here waits on the link page; the account's password hands
// the account over to it, and the link step is used up.
func TestOIDCLink(t *testing.T) {
	srv, a, idp := oidcServer(t, false)
	do(a, "POST", "/api/auth/setup", `{"setupToken":"setup","email":"admin@b.c","name":"Admin","password":"correct horse"}`, "", "")
	idp.SignIn(&clienttest.User{Subject: "sub-admin", Email: "admin@b.c"})
	b := newBrowser()
	if at := browse(t, b, srv.URL+client.StartPath); at.Path != "/link-account" {
		t.Fatalf("landed on %s", at)
	}
	if status, body := call(t, b, "GET", srv.URL+client.LinkPath, ""); status != http.StatusOK || !strings.Contains(body, `"admin@b.c"`) {
		t.Fatalf("pending: %d %s", status, body)
	}
	if status, body := call(t, b, "POST", srv.URL+client.LinkPath, `{"password":"wrong password"}`); status != http.StatusUnauthorized {
		t.Fatalf("wrong password: %d %s", status, body)
	}
	if status, body := call(t, b, "POST", srv.URL+client.LinkPath, `{"password":"correct horse"}`); status != http.StatusOK {
		t.Fatalf("link: %d %s", status, body)
	}
	if status, body := call(t, b, "GET", srv.URL+"/api/me", ""); status != http.StatusOK || !strings.Contains(body, `"admin@b.c"`) {
		t.Errorf("me: %d %s", status, body)
	}
	if status, _ := call(t, b, "GET", srv.URL+client.LinkPath, ""); status == http.StatusOK {
		t.Error("the link step is still there")
	}
	// Don't link: the waiting sign-in goes.
	idp.SignIn(&clienttest.User{Subject: "sub-other", Email: "admin@b.c"})
	other := newBrowser()
	browse(t, other, srv.URL+client.StartPath)
	if status, body := call(t, other, "DELETE", srv.URL+client.LinkPath, ""); status != http.StatusNoContent {
		t.Errorf("drop: %d %s", status, body)
	}
}

// Errors answer with their kind's status, the accounts module's kinds as kipitchat's own.
func TestFailStatus(t *testing.T) {
	a := newAPI(t)
	for err, want := range map[error]int{
		accounts.ErrNotAdmin: http.StatusForbidden,
		&domain.Error{Kind: accounts.ErrNotFound, Code: "gone"}: http.StatusNotFound,
		accounts.ErrLastAdmin: http.StatusConflict,
		&domain.Error{Kind: domain.ErrLimited, Code: "too_many_attempts"}: http.StatusTooManyRequests,
		accounts.ErrSignedOut:                            http.StatusUnauthorized,
		fmt.Errorf("bare: %w", accounts.ErrNotFound):     http.StatusNotFound,
		fmt.Errorf("bare: %w", accounts.ErrConflict):     http.StatusConflict,
		fmt.Errorf("bare: %w", accounts.ErrInvalid):      http.StatusBadRequest,
		fmt.Errorf("bare: %w", accounts.ErrUnauthorized): http.StatusUnauthorized,
		errors.New("disk full"):                          http.StatusInternalServerError,
	} {
		w := httptest.NewRecorder()
		a.fail(w, err)
		if w.Code != want {
			t.Errorf("%v: %d, want %d", err, w.Code, want)
		}
	}
}

// Over HTTPS the session cookie is a __Host- one: Secure, on /, no Domain, so a sibling subdomain can't set or shadow
// it (#74). Plain HTTP (dev) keeps the plain name.
func TestHostCookie(t *testing.T) {
	a := newAPIWith(t, func(c *config.Config) { c.CookieSecure = true })
	w := do(a, "POST", "/api/auth/setup", `{"setupToken":"setup","email":"admin@b.c","name":"Admin","password":"correct horse"}`, "", "")
	var found bool
	for _, c := range w.Result().Cookies() {
		if c.Name == "__Host-kipitchat_session" {
			found = c.Secure && c.Path == "/" && c.Domain == "" && c.HttpOnly
		}
	}
	if w.Code != http.StatusCreated || !found {
		t.Errorf("setup over HTTPS = %d %v", w.Code, w.Result().Cookies())
	}
}
