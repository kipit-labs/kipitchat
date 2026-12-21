package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The app's routes get index.html; a file of another release under /assets is missing, not the app; the home page has
// one address, /.
func TestHandler(t *testing.T) {
	for path, want := range map[string]int{"/": http.StatusOK, "/c/some/channel": http.StatusOK, "/assets/index-gone.js": http.StatusNotFound,
		"/home.html": http.StatusMovedPermanently, "/home.fr.open.html": http.StatusMovedPermanently} {
		rec := httptest.NewRecorder()
		Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("%s: %d, want %d", path, rec.Code, want)
		}
	}
}
