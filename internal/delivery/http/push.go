package http

import (
	"net/http"

	"github.com/kipit-labs/kipitchat/internal/usecase/push"
)

// mountPush serves the browsers a person gets pushes on. A browser subscribes with the session it is signed in with,
// and gets pushes while that session lasts.
func (a *API) mountPush(mux *http.ServeMux, p *push.Service) {
	mux.HandleFunc("GET /api/push", func(w http.ResponseWriter, r *http.Request) {
		out, err := p.Devices(r.Context(), a.me(r))
		a.reply(w, http.StatusOK, out, err)
	})
	mux.HandleFunc("PUT /api/push/subscription", func(w http.ResponseWriter, r *http.Request) {
		var in push.Subscription
		if a.decode(w, r, &in) {
			u, sess, _ := a.acc.User(r)
			a.reply(w, http.StatusNoContent, nil, p.Subscribe(r.Context(), u.ID, sess.ID, in))
		}
	})
	mux.HandleFunc("DELETE /api/push/subscription", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Endpoint string }
		if a.decode(w, r, &in) {
			a.reply(w, http.StatusNoContent, nil, p.Unsubscribe(r.Context(), a.me(r), in.Endpoint))
		}
	})
}
