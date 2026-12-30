package http

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"
	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/users"
)

// publicRoutes are kipitchat's own routes reachable without a session, beside the accounts module's.
var publicRoutes = []string{
	"GET /api/health",
	"GET " + client.StartPath,
	"GET " + client.CallbackPath, // the browser's sign-in cookie and the provider's code are the credential
	// kipitid's poke says only "pull": anyone may send one (client.PokePath).
	"POST " + client.PokePath,
	// A community invite's preview: the code is the credential.
	"GET /api/invites/{code}",
	homeRoute,
}

// mountAccounts serves the accounts module's routes (sign-in, sign-up, account, sessions, passkeys, second factors,
// invites, members, audit) on mux.
func (a *API) mountAccounts(mux *http.ServeMux, s Services) {
	o := accountshttp.Options[domain.User]{Cookie: "kipitchat", Secure: a.cfg.CookieSecure, Log: a.log,
		WriteError: func(w http.ResponseWriter, _ *http.Request, err error) { a.fail(w, err) },
		State:      a.state,
		UpdateMe: func(ctx context.Context, me domain.User, decode func(any) error) (domain.User, error) {
			var p users.Profile
			if err := decode(&p); err != nil {
				return domain.User{}, err
			}
			return s.Users.UpdateMe(ctx, me, p)
		},
		Public: publicRoutes, LocalOff: a.cfg.LocalLoginOff, MailOff: a.cfg.SMTPHost == "", PasskeysOff: s.PasskeysOff,
		ProvidersOff: true}
	if a.oidc != nil {
		o.Home = home{a}
	}
	a.acc = accountshttp.Mount(mux, s.Accounts, o)
}

// state adds to the module's the provider people sign in at (its issuer URL: the sign-in page names its host),
// that friends are on, connected to kipitid its account page, which links back here, whether GIFs are on, how large a
// file other than a picture may be, and whether screens may be shared.
func (a *API) state(_ context.Context, st accounts.State[domain.User]) any {
	out := struct {
		accounts.State[domain.User]
		OIDC    string `json:"oidc,omitempty"`
		Account string `json:"account,omitempty"`
		// Theme is the look kipitid's admin has the app take, left out for its own.
		Theme   client.Theme `json:"theme,omitzero"`
		Friends bool         `json:"friends,omitempty"`
		GIFs    bool         `json:"gifs,omitempty"`
		MaxFile int64        `json:"max_file,omitempty"`
		Screens bool         `json:"screens,omitempty"`
	}{State: st, OIDC: a.cfg.OIDCIssuer, Friends: a.friends, GIFs: a.gifs.On(), MaxFile: a.maxFile, Screens: a.cfg.MaxScreens > 0}
	if a.kipitid {
		out.Account = strings.TrimSuffix(a.cfg.OIDCIssuer, "/") + "/account?" + url.Values{"from": {a.cfg.OIDCClientID}}.Encode()
	}
	if a.theme != nil {
		out.Theme = a.theme()
	}
	return out
}
