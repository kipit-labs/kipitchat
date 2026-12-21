package http

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/http"
	"slices"
	"strings"
)

// homeRoute is the app's front door, served by the API for its session check; every other page is web.Handler's.
const homeRoute = "GET /{$}"

// langCookie holds the language picked on this device, by the home page's links or by the app (web/src/i18n).
const langCookie = "lang"

// languages are the ones the home page is prerendered in, English first: the default.
var languages = []string{"en", "fr"}

// homeFile is the page web/scripts/prerender.mjs writes for a language, with registration open or not.
func homeFile(lang string, open bool) string {
	if open {
		return "home." + lang + ".open.html"
	}
	return "home." + lang + ".html"
}

// mountHome serves /: the app to the signed-in, the home page to everyone else. The app too when it has something to
// say to the signed-out (the first admin's setup, a failed provider sign-in), or when there is no home page (the web app isn't built).
func (a *API) mountHome(mux *http.ServeMux, s Services) {
	homes := map[string][]byte{}
	for _, lang := range languages {
		for _, open := range []bool{false, true} {
			if page, err := fs.ReadFile(s.Web, homeFile(lang, open)); err == nil {
				homes[homeFile(lang, open)] = bytes.ReplaceAll(page, []byte("{{APP_URL}}"), []byte(a.cfg.AppURL))
			}
		}
	}
	mux.HandleFunc(homeRoute, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if lang := q.Get("lang"); slices.Contains(languages, lang) {
			// Not HttpOnly: the app reads and writes it too.
			http.SetCookie(w, &http.Cookie{Name: langCookie, Value: lang, Path: "/", MaxAge: 365 * 24 * 3600, SameSite: http.SameSiteLaxMode})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Vary", "Cookie, Accept-Language")
		// What the app's sign-in page goes by; no user for a session that ended.
		st, err := s.Accounts.State(r.Context(), a.acc.SessionToken(r))
		if err != nil {
			a.log.Error("the home page's sign-in state", "err", err)
		}
		home := homes[homeFile(visitorLanguage(r), st.RegistrationOpen)]
		if err != nil || st.User != nil || st.SetupRequired || q.Has("external_error") || home == nil {
			http.ServeFileFS(w, r, s.Web, "index.html")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(home)
	})
}

// visitorLanguage is the language picked on this device, else the first supported one the browser lists, else English.
func visitorLanguage(r *http.Request) string {
	if c, err := r.Cookie(langCookie); err == nil && slices.Contains(languages, c.Value) {
		return c.Value
	}
	// Browsers list languages by preference, so the q-values are not needed.
	for tag := range strings.SplitSeq(r.Header.Get("Accept-Language"), ",") {
		tag, _, _ = strings.Cut(strings.TrimSpace(tag), ";")
		base, _, _ := strings.Cut(tag, "-")
		if base = strings.ToLower(base); slices.Contains(languages, base) {
			return base
		}
	}
	return languages[0]
}

// Robots lets crawlers in, but not into the API.
func Robots(appURL string) http.HandlerFunc {
	return text("text/plain; charset=utf-8", fmt.Sprintf("User-agent: *\nDisallow: /api/\n\nSitemap: %s/sitemap.xml\n", appURL))
}

// Sitemap lists the one page there is to index.
func Sitemap(appURL string) http.HandlerFunc {
	return text("application/xml; charset=utf-8", fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>%s/</loc></url>
</urlset>
`, appURL))
}

func text(contentType, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write([]byte(body))
	}
}
