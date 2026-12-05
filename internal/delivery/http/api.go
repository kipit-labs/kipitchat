// Package http exposes the use cases over JSON/HTTP.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"
	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/channels"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
	"github.com/kipit-labs/kipitchat/internal/usecase/gifs"
	"github.com/kipit-labs/kipitchat/internal/usecase/messages"
	"github.com/kipit-labs/kipitchat/internal/usecase/push"
	"github.com/kipit-labs/kipitchat/internal/usecase/users"
	"github.com/kipit-labs/kipitchat/internal/usecase/voice"
)

// Codes the API itself answers with, next to domain.Codes, accounts.Codes and accountshttp.Codes; each needs a
// translation under errors.<code> in web/src/locales.
var apiCodes []string

// Services are the use cases the API serves.
type Services struct {
	// Accounts is the accounts module's service; Users kipitchat's own of the accounts.
	Accounts *accounts.Service[domain.User]
	Users    *users.Service
	// Communities and Channels are kipitchat's communities and their channels.
	Communities *communities.Service
	Channels    *channels.Service
	// Messages are the channels' messages; Hub sends what changes to the members online.
	Messages *messages.Service
	Hub      *ws.Hub
	// Push sends the pushes a message makes, and keeps the browsers they go to.
	Push *push.Service
	// Voice keeps who is in which voice channel.
	Voice *voice.Service
	// GIFs are the GIF picker's, through the provider: off without one.
	GIFs *gifs.Service
	// PasskeysOff is whether Accounts has no passkeys (the app URL isn't at a domain name): their routes aren't served.
	PasskeysOff bool
	// Poke is kipitid's poke, when connected to it: nil otherwise.
	Poke http.HandlerFunc
	// Kipitid is whether the provider is kipitid: its account page then links back here.
	Kipitid bool
}

type API struct {
	acc     *accountshttp.Server[domain.User]
	cfg     config.Config
	log     *slog.Logger
	limiter accountshttp.Limiter // forged sign-in callbacks, per network
	oidc    *client.Client       // nil: no provider
	kipitid bool
	hub     *ws.Hub
	voice   *voice.Service
	gifs    *gifs.Service
	handler http.Handler
}

func New(s Services, cfg config.Config, log *slog.Logger) *API {
	a := &API{cfg: cfg, log: log, limiter: accountshttp.NewLimiter(10, 15*time.Minute), kipitid: s.Kipitid, hub: s.Hub, voice: s.Voice, gifs: s.GIFs}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	if cfg.OIDCIssuer != "" {
		a.oidc = newOIDC(a)
		mux.HandleFunc("GET "+client.StartPath, a.oidc.Start)
		mux.HandleFunc("GET "+client.CallbackPath, a.oidcCallback)
	}
	if s.Poke != nil {
		mux.HandleFunc("POST "+client.PokePath, s.Poke)
	}
	a.mountAccounts(mux, s)
	a.mountCommunities(mux, s.Communities, s.Channels)
	a.mountMessages(mux, s.Messages, s.Hub, s.Push)
	a.mountPush(mux, s.Push)
	a.mountGIFs(mux, s.GIFs)
	mux.HandleFunc("GET /api/communities/{id}/voice", func(w http.ResponseWriter, r *http.Request) {
		out, err := s.Voice.Participants(r.Context(), a.me(r), r.PathValue("id"))
		a.reply(w, http.StatusOK, nonNil(out), err)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, accountshttp.CodeNotFound, "no such endpoint", nil)
	})
	a.handler = a.acc.Protect(mux)
	return a
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.handler.ServeHTTP(w, r) }

func (a *API) fail(w http.ResponseWriter, err error) {
	var ce *domain.Error
	switch {
	case errors.As(err, &ce):
		writeError(w, status(ce.Kind), ce.Code, ce.Msg, ce.Params)
	case domain.IsKind(err, domain.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, accounts.ErrSignedOut.Code, accounts.ErrSignedOut.Msg, nil)
	case domain.IsKind(err, domain.ErrInvalid):
		writeError(w, http.StatusBadRequest, accountshttp.CodeInvalid, err.Error(), nil)
	case domain.IsKind(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, accountshttp.CodeNotFound, "not found", nil)
	case domain.IsKind(err, domain.ErrConflict):
		writeError(w, http.StatusConflict, accountshttp.CodeConflict, "already exists", nil)
	case errors.Is(err, context.Canceled):
		// The client went away (a reload, a closed tab): nobody reads the answer.
		a.log.Debug("request canceled", "err", err)
		w.WriteHeader(499)
	default:
		a.log.Error("request failed", "err", err)
		writeError(w, http.StatusInternalServerError, accountshttp.CodeInternal, "internal error", nil)
	}
}

// status is the HTTP status of a coded error's kind, kipitchat's or the accounts module's.
func status(kind error) int {
	switch {
	case domain.IsKind(kind, domain.ErrUnauthorized):
		return http.StatusUnauthorized
	case domain.IsKind(kind, domain.ErrForbidden):
		return http.StatusForbidden
	case domain.IsKind(kind, domain.ErrNotFound):
		return http.StatusNotFound
	case domain.IsKind(kind, domain.ErrConflict):
		return http.StatusConflict
	case domain.IsKind(kind, domain.ErrLimited):
		return http.StatusTooManyRequests
	case domain.IsKind(kind, domain.ErrUnavailable):
		return http.StatusServiceUnavailable
	default:
		return http.StatusBadRequest
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

type apiError struct {
	Error  string         `json:"error"`
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code, msg string, params map[string]any) {
	writeJSON(w, status, apiError{Error: msg, Code: code, Params: params})
}
