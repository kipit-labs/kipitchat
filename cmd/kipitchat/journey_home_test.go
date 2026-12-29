package main

import (
	"net/http"
	"strings"
	"testing"
)

// The front door on the real wiring. web/dist may be the stub, so this checks the headers and the files around the page;
// which page is served is TestHomeOrApp's (internal/delivery/http) and web/e2e/home.e2e.ts's.
func TestJourneyHome(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	admin := app.setUp(t)
	for name, c := range map[string]*client{"signed out": app.client(t), "signed in": admin} {
		r := c.do("GET", "/", nil, nil)
		want(t, name, r, http.StatusOK)
		if r.header.Get("Cache-Control") != "no-cache" || r.header.Get("Vary") != "Cookie, Accept-Language" ||
			!strings.HasPrefix(r.header.Get("Content-Type"), "text/html") || r.header.Get("Content-Security-Policy") == "" {
			t.Errorf("%s: %v", name, r.header)
		}
	}
	for path, says := range map[string]string{"/robots.txt": "Sitemap: http://kipitchat.test/sitemap.xml", "/sitemap.xml": "<loc>http://kipitchat.test/</loc>"} {
		if r := admin.do("GET", path, nil, nil); r.status != http.StatusOK || !strings.Contains(r.String(), says) {
			t.Errorf("%s: %d %s", path, r.status, r)
		}
	}
}
