package http

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"
	"github.com/kipit-labs/kipitid/client"
)

// oidcApp is the API as the client module's App: the provider vouched for someone, the accounts module signs them in.
type oidcApp struct{ a *API }

func newOIDC(a *API) *client.Client {
	return client.New(client.Config{Issuer: a.cfg.OIDCIssuer, ClientID: a.cfg.OIDCClientID, ClientSecret: a.cfg.OIDCClientSecret,
		AppURL: a.cfg.AppURL, SecureCookies: a.cfg.CookieSecure}, oidcApp{a})
}

func (o oidcApp) SignIn(w http.ResponseWriter, r *http.Request, id client.Identity) error {
	err := o.a.acc.SignInHome(w, r, o.a.identity(id))
	if errors.Is(err, accounts.ErrLinkRequired) { // kept for the link page, in this browser
		o.a.oidc.HoldLink(w, r, id)
	}
	return err
}

// Failed sends the browser back to the sign-in page, which shows what went wrong (?external_error=<code>), or to the
// link page.
func (o oidcApp) Failed(w http.ResponseWriter, r *http.Request, err error) {
	var ce *client.Error
	var ae *accounts.Error
	code := "internal"
	switch {
	case errors.Is(err, accounts.ErrLinkRequired):
		http.Redirect(w, r, "/link-account", http.StatusFound)
		return
	case errors.As(err, &ce):
		code = ce.Code
		o.a.log.Info("OpenID Connect sign-in failed", "err", err)
		if ce == client.ErrRefused || ce == client.ErrExpired { // a code or sign-in cookie that wasn't the browser's
			o.a.limiter.Fail(r)
		}
	case errors.As(err, &ae):
		code = ae.Code
	default:
		o.a.log.Error("OpenID Connect sign-in failed", "err", err)
	}
	http.Redirect(w, r, "/?"+url.Values{"external_error": {code}}.Encode(), http.StatusFound)
}

func (a *API) identity(id client.Identity) accounts.Identity {
	return accounts.Identity{Issuer: a.cfg.OIDCIssuer, Subject: id.Subject, Email: id.Email, EmailVerified: id.EmailVerified,
		Name: id.Name, Username: id.Username, Admin: id.Admin, IDToken: id.IDToken, SID: id.SID, AuthTime: id.AuthTime, MFA: id.MFA}
}

// home is the client module's held sign-ins as the link step of accountshttp.
type home struct{ a *API }

func (h home) Pending(r *http.Request) (accounts.Identity, bool) {
	id, ok := h.a.oidc.PendingLink(r)
	return h.a.identity(id), ok
}

func (h home) Claim(r *http.Request) (accounts.Identity, func(bool), bool) {
	id, release, ok := h.a.oidc.ClaimLink(r)
	return h.a.identity(id), release, ok
}

func (h home) Drop(w http.ResponseWriter, r *http.Request) { h.a.oidc.DropLink(w, r) }

func (h home) SignOutURL(ctx context.Context, idToken string) (string, error) {
	return h.a.oidc.SignOutURL(ctx, idToken)
}

// oidcCallback is the client's callback under the per-network failure limiter: each redeemed code counts at the
// provider against the app's own address, so forged callbacks (a sign-in cookie of their own and a bogus code) are
// stopped here before the provider stops answering the app.
func (a *API) oidcCallback(w http.ResponseWriter, r *http.Request) {
	if !a.limiter.Allow(r) {
		http.Redirect(w, r, "/?external_error="+accountshttp.CodeTooManyAttempts, http.StatusFound)
		return
	}
	a.oidc.Callback(w, r)
}
