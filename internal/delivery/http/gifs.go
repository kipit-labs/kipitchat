package http

import (
	"io"
	"net/http"
	"strconv"

	"github.com/kipit-labs/kipitchat/internal/usecase/gifs"
)

// mountGIFs serves the GIF picker's search and the GIFs' files, both from the provider through the server: browsers
// never reach it, so it never sees who views what. Under /api, which the service worker never caches.
func (a *API) mountGIFs(mux *http.ServeMux, g *gifs.Service) {
	mux.HandleFunc("GET /api/gifs", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page := 1
		if p := q.Get("page"); p != "" {
			page, _ = strconv.Atoi(p) // not a number: 0, refused
		}
		out, err := g.Search(r.Context(), a.me(r), q.Get("q"), page)
		a.reply(w, http.StatusOK, nonNil(out), err)
	})
	mux.HandleFunc("GET /api/gifs/{slug}/{file}", func(w http.ResponseWriter, r *http.Request) {
		m, err := g.Media(r.Context(), a.me(r), r.PathValue("slug"), r.PathValue("file"))
		if err != nil {
			a.fail(w, err)
			return
		}
		defer m.Body.Close()
		h := w.Header()
		h.Set("Content-Type", m.Type) // an image type: the provider's adapter takes no other
		if m.Size >= 0 {
			h.Set("Content-Length", strconv.FormatInt(m.Size, 10))
		}
		// An hour in the browser, then asked again: KLIPY's terms forbid keeping copies (see docs/design.md, GIFs).
		h.Set("Cache-Control", "private, max-age=3600")
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		// Streamed as it comes, never held whole in memory.
		if _, err := io.Copy(w, m.Body); err != nil {
			a.log.Debug("GIF stream cut", "err", err)
		}
	})
}
