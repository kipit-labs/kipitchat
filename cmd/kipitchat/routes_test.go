package main

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"
	"github.com/kipit-labs/kipitid/accounts/smtp/smtptest"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/domain"
)

type access int

const (
	public access = iota
	member        // any signed-in user
	admin
)

// routeAccess is every API route and who may call it: kipitchat's own, and the accounts module's as accountshttp
// declares them (public, or under /api/admin for admins, else members).
var routeAccess = func() map[string]access {
	m := map[string]access{}
	for _, route := range accountsRoutes() {
		_, path, _ := strings.Cut(route, " ")
		switch {
		case accountshttp.Public(route):
			m[route] = public
		case strings.HasPrefix(path, "/api/admin/"):
			m[route] = admin
		default:
			m[route] = member
		}
	}
	for route, who := range ownRoutes {
		m[route] = who
	}
	return m
}()

// accountsRoutes are the accounts module's routes as kipitchat mounts them connected to a provider: no outside
// providers, its home provider's link step.
func accountsRoutes() []string {
	return accountshttp.Options[domain.User]{ProvidersOff: true, Home: noHome{},
		UpdateMe: func(context.Context, domain.User, func(any) error) (domain.User, error) { return domain.User{}, nil }}.Routes()
}

type noHome struct{}

func (noHome) Pending(*http.Request) (accounts.Identity, bool) { return accounts.Identity{}, false }
func (noHome) Claim(*http.Request) (accounts.Identity, func(bool), bool) {
	return accounts.Identity{}, nil, false
}
func (noHome) Drop(http.ResponseWriter, *http.Request) {}

func (noHome) SignOutURL(context.Context, string) (string, error) { return "", nil }

// ownRoutes are kipitchat's own API routes and who may call them.
var ownRoutes = map[string]access{
	"GET /{$}":                    public, // the home page, or the app for the signed-in (journey_home_test.go)
	"GET /api/health":             public,
	"GET /api/auth/oidc/start":    public,
	"GET /api/auth/oidc/callback": public,
	"POST /api/kipitid/poke":      public,
	// Communities: any signed-in user, who gets not found for a community they aren't in, and the role checks of
	// journey_communities_test.go.
	"GET /api/communities":                        member,
	"POST /api/communities":                       member,
	"GET /api/communities/{id}":                   member,
	"PATCH /api/communities/{id}":                 member,
	"DELETE /api/communities/{id}":                member,
	"GET /api/communities/{id}/members":           member,
	"PATCH /api/communities/{id}/members/{user}":  member,
	"DELETE /api/communities/{id}/members/{user}": member,
	"GET /api/communities/{id}/bans":              member,
	"PUT /api/communities/{id}/bans/{user}":       member,
	"DELETE /api/communities/{id}/bans/{user}":    member,
	"GET /api/communities/{id}/invites":           member,
	"POST /api/communities/{id}/invites":          member,
	"DELETE /api/communities/{id}/invites/{code}": member,
	"PUT /api/communities/{id}/channels/order":    member,
	"GET /api/invites/{code}":                     public, // the preview: the code is the credential
	"POST /api/invites/{code}":                    member,
	"POST /api/channels":                          member,
	"PATCH /api/channels/{id}":                    member,
	"DELETE /api/channels/{id}":                   member,
	// Who is in a channel, for those in it; adding and removing, its admins (journey_private_test.go).
	"GET /api/channels/{id}/members":           member,
	"PUT /api/channels/{id}/members/{user}":    member,
	"DELETE /api/channels/{id}/members/{user}": member,
	// Messages and the socket: members of the channel's community, the others get not found
	// (journey_messages_test.go, journey_socket_test.go).
	"GET /api/channels/{id}/messages":          member,
	"POST /api/channels/{id}/messages":         member,
	"PATCH /api/channels/{id}/messages/{msg}":  member,
	"DELETE /api/channels/{id}/messages/{msg}": member,
	"GET /api/ws": member,
	// Reactions: as the messages they are on (journey_reactions_test.go).
	"PUT /api/channels/{id}/messages/{msg}/reactions/{emoji}":    member,
	"DELETE /api/channels/{id}/messages/{msg}/reactions/{emoji}": member,
	// Search: as the messages it finds (journey_search_test.go).
	"GET /api/search": member,
	// Pictures: as the messages they are in (journey_pictures_test.go).
	"POST /api/channels/{id}/pictures":      member,
	"GET /api/channels/{id}/pictures/{msg}": member,
	// Files: likewise (journey_files_test.go).
	"POST /api/channels/{id}/files":      member,
	"GET /api/channels/{id}/files/{msg}": member,
	// Link previews: likewise (journey_previews_test.go).
	"GET /api/channels/{id}/previews/{msg}":            member,
	"DELETE /api/channels/{id}/messages/{msg}/preview": member,
	// Unreads: yours, in the communities you are a member of; another's channel or message is not found
	// (journey_unreads_test.go).
	"GET /api/unreads":                 member,
	"PUT /api/channels/{id}/read":      member,
	"PUT /api/channels/{id}/notify":    member,
	"PUT /api/communities/{id}/notify": member,
	// Push: your own browsers; another's endpoint is left alone (journey_push_test.go).
	"GET /api/push":                 member,
	"PUT /api/push/subscription":    member,
	"DELETE /api/push/subscription": member,
	// Voice: who is in a community's voice channels, for its members (journey_voice_test.go).
	"GET /api/communities/{id}/voice": member,
	// Friends: yours at kipitid, served connected to it or since leaving it (journey_friends_test.go). Unlike the other apps, no profile
	// answers signed out.
	"GET /api/social/connections":         member,
	"GET /api/social/people/{id}":         member,
	"PUT /api/social/friends/{id}":        member,
	"GET /api/social/people/{id}/picture": member,
	// Blocks: yours, on any server (journey_blocks_test.go).
	"GET /api/social/blocks":          member,
	"PUT /api/social/blocks/{id}":     member,
	"DELETE /api/social/blocks/{id}":  member,
	"DELETE /api/social/friends/{id}": member,
	// Private conversations: yours; another's channel is not found (journey_directs_test.go).
	"GET /api/directs":        member,
	"PUT /api/directs/{user}": member,
	"GET /api/directs/voice":  member,
	// GIFs: the provider's, through the server, for the signed-in (journey_gifs_test.go).
	"GET /api/trips":                           member,
	"GET /api/trips/{trip}":                    member,
	"GET /api/trips/{trip}/hikes/{id}":         member,
	"GET /api/trips/{trip}/polls/{id}":         member,
	"PUT /api/trips/{trip}/polls/{id}/answers": member,
	"POST /api/trips/{trip}/photos":            member,
	"GET /api/gifs":                            member,
	"GET /api/gifs/{slug}/{file}":              member,
}

func path(pattern string) string {
	return strings.NewReplacer("{$}", "", "{id}", "01JDZ0000000000000000000ZZ", "{sid}", "01JDZ0000000000000000000ZX", "{group}", "admin",
		"{user}", "01JDZ0000000000000000000ZY", "{code}", "NOSUCHCODE", "{msg}", "01JDZ0000000000000000000ZW", "{trip}", "01JDZ0000000000000000000ZV", "{slug}", "cat-dance", "{file}", "md.webp").Replace(pattern)
}

// Signed out, only public routes answer; members are refused admin routes. Connected to kipitid and
// sending email, so their routes are there too.
func TestRoutesRefuseWhoMayNotCallThem(t *testing.T) {
	t.Parallel()
	srv := smtptest.NewServer(t)
	app := newTestAppWith(t, func(c *config.Config) {
		withOIDC(clienttest.NewKipitid(t, "kipitchat", oidcSecret).Provider, false)(c)
		c.SMTPHost, c.SMTPPort, c.SMTPSecurity, c.SMTPFrom = "127.0.0.1", srv.Port, "none", "chat@kipitchat.test"
	})
	adm := app.setUp(t)
	mem := app.join(t, adm, "member@kipitchat.test", "Member")
	anon := app.client(t)
	for route, who := range routeAccess {
		method, pattern, _ := strings.Cut(route, " ")
		if route == "POST /api/auth/logout" {
			continue // would end the session the other checks use
		}
		t.Run(route, func(t *testing.T) {
			r := anon.do(method, path(pattern), "{}", nil)
			signedOut := r.status == http.StatusUnauthorized && r.code() == "signed_out"
			if signedOut != (who == member || who == admin) {
				t.Errorf("signed out: %d %s", r.status, r)
			}
			r = mem.do(method, path(pattern), "{}", nil)
			if refused := r.status == http.StatusForbidden && r.code() == "admin_only"; refused != (who == admin) {
				t.Errorf("member: %d %s", r.status, r)
			}
			if who != public && r.status == http.StatusUnauthorized {
				t.Errorf("member signed out: %s", r)
			}
		})
	}
}

// A mutation from another site is refused before it reaches any route, even
// with a valid session; reads and the app itself are served with the
// security headers.
func TestCrossSiteAndHeaders(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	adm := app.setUp(t)
	req, _ := http.NewRequest("POST", app.url+"/api/admin/invites", strings.NewReader(`{"email":"x@kipitchat.test"}`))
	req.Header.Set("Origin", "https://evil.example")
	res, err := adm.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site invite: %d", res.StatusCode)
	}
	var pending []any
	adm.do("GET", "/api/admin/invites", nil, &pending)
	if len(pending) != 0 {
		t.Errorf("cross-site invite created: %v", pending)
	}

	want(t, "unknown endpoint", adm.do("GET", "/api/nope", nil, nil), http.StatusNotFound, "not_found")
	for _, p := range []string{"/", "/c/01JDZ0000000000000000000ZZ", "/api/health"} {
		r := adm.do("GET", p, nil, nil)
		if r.status >= 300 || r.header.Get("X-Content-Type-Options") != "nosniff" || r.header.Get("Content-Security-Policy") == "" {
			t.Errorf("%s: %d %v", p, r.status, r.header)
		}
	}
}
