package http

import (
	"io"
	"net/http"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/messages"
)

// mountTrips serves the trips of kipitogether the person is in, for the composer to pick from and for the cards under
// the links to them. Each reader asks for their own: a link to a trip they aren't in is a 404.
func (a *API) mountTrips(mux *http.ServeMux, app domain.TripsApp) {
	asker := func(r *http.Request) domain.Asker {
		u, sess, _ := a.acc.User(r)
		return domain.Asker{User: u.ID, SID: sess.SID}
	}
	mux.HandleFunc("GET /api/trips", func(w http.ResponseWriter, r *http.Request) {
		if app == nil {
			writeJSON(w, http.StatusOK, nil)
			return
		}
		out, err := app.Trips(r.Context(), asker(r))
		a.reply(w, http.StatusOK, out, err)
	})
	mux.HandleFunc("GET /api/trips/{trip}", func(w http.ResponseWriter, r *http.Request) {
		if app == nil {
			a.fail(w, domain.ErrNotFound)
			return
		}
		out, err := app.Trip(r.Context(), asker(r), r.PathValue("trip"))
		a.reply(w, http.StatusOK, out, err)
	})
	mux.HandleFunc("GET /api/trips/{trip}/hikes/{id}", func(w http.ResponseWriter, r *http.Request) {
		if app == nil {
			a.fail(w, domain.ErrNotFound)
			return
		}
		out, err := app.Hike(r.Context(), asker(r), r.PathValue("trip"), r.PathValue("id"))
		a.reply(w, http.StatusOK, out, err)
	})
	mux.HandleFunc("GET /api/trips/{trip}/polls/{id}", func(w http.ResponseWriter, r *http.Request) {
		if app == nil {
			a.fail(w, domain.ErrNotFound)
			return
		}
		out, err := app.Poll(r.Context(), asker(r), r.PathValue("trip"), r.PathValue("id"))
		a.reply(w, http.StatusOK, out, err)
	})
	mux.HandleFunc("PUT /api/trips/{trip}/polls/{id}/answers", func(w http.ResponseWriter, r *http.Request) {
		if app == nil {
			a.fail(w, domain.ErrNotFound)
			return
		}
		var in map[string]string
		if !a.decode(w, r, &in) {
			return
		}
		if len(in) == 0 { // null too
			a.fail(w, domain.ErrInvalid)
			return
		}
		a.reply(w, http.StatusNoContent, nil, app.AnswerPoll(r.Context(), asker(r), r.PathValue("trip"), r.PathValue("id"), in))
	})
	// The body is the photo itself: it goes through to kipitdocs, never kept here.
	mux.HandleFunc("POST /api/trips/{trip}/photos", func(w http.ResponseWriter, r *http.Request) {
		if app == nil {
			a.fail(w, domain.ErrNotFound)
			return
		}
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(messages.PictureTime)) // not every writer has one
		r.Body = http.MaxBytesReader(w, r.Body, domain.MaxAlbumPhoto)
		err := app.AddPhoto(r.Context(), asker(r), r.PathValue("trip"), r.Body)
		// Refused before its end, the rest is read: the browser would see a cut connection instead of the answer.
		_, _ = io.Copy(io.Discard, r.Body)
		a.reply(w, http.StatusNoContent, nil, err)
	})
}
