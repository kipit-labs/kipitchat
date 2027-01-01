package http

import (
	"net/http"

	"github.com/kipit-labs/kipitchat/internal/domain"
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
}
