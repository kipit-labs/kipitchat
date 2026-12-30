package http

import (
	"context"
	"encoding/json"
	"mime"
	"net/http"
	"time"

	"github.com/kipit-labs/kipitid/accounts/accountshttp"

	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
)

// previewFails is how many invite codes that don't exist a network may look up in 15 minutes.
const previewFails = 30

// mountCommunities serves the communities, their members, bans, invites and channels. Who may do what is the use
// cases' to tell: a community someone isn't in is not found for them.
func (a *API) mountCommunities(mux *http.ServeMux, s Services) {
	c, ch := s.Communities, s.Channels
	mux.HandleFunc("GET /api/communities", func(w http.ResponseWriter, r *http.Request) {
		list, err := c.List(r.Context(), a.me(r))
		a.reply(w, http.StatusOK, nonNil(list), err)
	})
	mux.HandleFunc("POST /api/communities", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name string }
		if a.decode(w, r, &in) {
			out, err := c.Create(r.Context(), a.me(r), in.Name)
			a.reply(w, http.StatusCreated, out, err)
		}
	})
	mux.HandleFunc("GET /api/communities/{id}", func(w http.ResponseWriter, r *http.Request) {
		me, id := a.me(r), r.PathValue("id")
		out, err := c.Get(r.Context(), me, id)
		if err != nil {
			a.fail(w, err)
			return
		}
		chs, err := ch.List(r.Context(), me, id)
		a.reply(w, http.StatusOK, struct {
			domain.Community
			Channels []domain.Channel `json:"channels"`
		}{out, nonNil(chs)}, err)
	})
	mux.HandleFunc("PATCH /api/communities/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name string }
		if a.decode(w, r, &in) {
			out, err := c.Rename(r.Context(), a.me(r), r.PathValue("id"), in.Name)
			a.reply(w, http.StatusOK, out, err)
		}
	})
	mux.HandleFunc("DELETE /api/communities/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		err := c.Delete(r.Context(), a.me(r), id)
		if err == nil {
			a.voice.DropCommunity(id)
		}
		a.reply(w, http.StatusNoContent, nil, err)
	})

	mux.HandleFunc("PUT /api/communities/{id}/notify", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Level domain.NotifyLevel }
		if a.decode(w, r, &in) {
			a.reply(w, http.StatusNoContent, nil, c.SetNotify(r.Context(), a.me(r), r.PathValue("id"), in.Level))
		}
	})
	mux.HandleFunc("GET /api/communities/{id}/members", func(w http.ResponseWriter, r *http.Request) {
		out, err := c.Members(r.Context(), a.me(r), r.PathValue("id"))
		a.reply(w, http.StatusOK, nonNil(out), err)
	})
	mux.HandleFunc("PATCH /api/communities/{id}/members/{user}", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Role domain.Role }
		if a.decode(w, r, &in) {
			user := r.PathValue("user")
			err := c.SetRole(r.Context(), a.me(r), r.PathValue("id"), user, in.Role)
			if err == nil {
				a.channelsChanged(r, user) // admins are in the private ones
			}
			a.reply(w, http.StatusNoContent, nil, err)
		}
	})
	mux.HandleFunc("DELETE /api/communities/{id}/members/{user}", func(w http.ResponseWriter, r *http.Request) {
		id, user := r.PathValue("id"), r.PathValue("user")
		err := c.Remove(r.Context(), a.me(r), id, user)
		if err == nil {
			a.removed(r, id, user)
		}
		a.reply(w, http.StatusNoContent, nil, err)
	})

	mux.HandleFunc("GET /api/communities/{id}/bans", func(w http.ResponseWriter, r *http.Request) {
		out, err := c.Bans(r.Context(), a.me(r), r.PathValue("id"))
		a.reply(w, http.StatusOK, nonNil(out), err)
	})
	mux.HandleFunc("PUT /api/communities/{id}/bans/{user}", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Reason string }
		if !a.decode(w, r, &in) {
			return
		}
		id, user := r.PathValue("id"), r.PathValue("user")
		err := c.Ban(r.Context(), a.me(r), id, user, in.Reason)
		if err == nil {
			a.removed(r, id, user)
		}
		a.reply(w, http.StatusNoContent, nil, err)
	})
	mux.HandleFunc("DELETE /api/communities/{id}/bans/{user}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, c.Unban(r.Context(), a.me(r), r.PathValue("id"), r.PathValue("user")))
	})

	mux.HandleFunc("GET /api/communities/{id}/invites", func(w http.ResponseWriter, r *http.Request) {
		out, err := c.Invites(r.Context(), a.me(r), r.PathValue("id"))
		a.reply(w, http.StatusOK, nonNil(out), err)
	})
	mux.HandleFunc("POST /api/communities/{id}/invites", func(w http.ResponseWriter, r *http.Request) {
		var in communities.InviteLimits
		if a.decode(w, r, &in) {
			out, err := c.CreateInvite(r.Context(), a.me(r), r.PathValue("id"), in)
			a.reply(w, http.StatusCreated, out, err)
		}
	})
	mux.HandleFunc("DELETE /api/communities/{id}/invites/{code}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, c.RevokeInvite(r.Context(), a.me(r), r.PathValue("id"), r.PathValue("code")))
	})
	// Signed out too (publicRoutes): the code is the credential, so codes that don't exist count against the network.
	previews := accountshttp.NewLimiter(previewFails, 15*time.Minute)
	mux.HandleFunc("GET /api/invites/{code}", func(w http.ResponseWriter, r *http.Request) {
		if !previews.Allow(r) {
			a.reply(w, 0, nil, accountshttp.ErrTooMany)
			return
		}
		me := "" // signed out; a.me knows no one on a public route
		if u, _, err := s.Accounts.Authenticate(r.Context(), a.acc.SessionToken(r)); err == nil {
			me = u.ID
		}
		out, err := c.Preview(r.Context(), me, r.PathValue("code"))
		if domain.IsKind(err, domain.ErrNotFound) {
			previews.Fail(r)
		} else {
			previews.Pass(r)
		}
		a.reply(w, http.StatusOK, out, err)
	})
	mux.HandleFunc("POST /api/invites/{code}", func(w http.ResponseWriter, r *http.Request) {
		out, err := c.Join(r.Context(), a.me(r), r.PathValue("code"))
		a.reply(w, http.StatusOK, out, err)
	})

	mux.HandleFunc("PUT /api/communities/{id}/channels/order", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ IDs []string }
		if a.decode(w, r, &in) {
			me, id := a.me(r), r.PathValue("id")
			sees, err := ch.OrderShowsTo(r.Context(), me, id, in.IDs)
			if err != nil {
				a.fail(w, err)
				return
			}
			out, err := ch.Order(r.Context(), me, id, in.IDs)
			if err == nil {
				a.fetchChannels(sees)
			}
			a.reply(w, http.StatusOK, out, err)
		}
	})
	mux.HandleFunc("POST /api/channels", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			CommunityID string `json:"community_id"`
			Kind        domain.ChannelKind
			Name        string
			Private     bool
		}
		if a.decode(w, r, &in) {
			out, err := ch.Create(r.Context(), a.me(r), in.CommunityID, in.Kind, in.Name, in.Private)
			if err == nil {
				a.tellChannel(r, out.ID)
			}
			a.reply(w, http.StatusCreated, out, err)
		}
	})
	mux.HandleFunc("PATCH /api/channels/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name string }
		if a.decode(w, r, &in) {
			out, err := ch.Rename(r.Context(), a.me(r), r.PathValue("id"), in.Name)
			if err == nil {
				a.tellChannel(r, out.ID)
			}
			a.reply(w, http.StatusOK, out, err)
		}
	})
	mux.HandleFunc("DELETE /api/channels/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		in, err := c.Audience(r.Context(), id) // before it goes
		if err == nil {
			err = ch.Delete(r.Context(), a.me(r), id)
		}
		if err == nil {
			a.voice.DropChannel(id)
			a.fetchChannels(in)
		}
		a.reply(w, http.StatusNoContent, nil, err)
	})
	mux.HandleFunc("GET /api/channels/{id}/members", func(w http.ResponseWriter, r *http.Request) {
		out, err := ch.Members(r.Context(), a.me(r), r.PathValue("id"))
		a.reply(w, http.StatusOK, nonNil(out), err)
	})
	access := func(change func(ctx context.Context, me, id, user string) error) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			user := r.PathValue("user")
			err := change(r.Context(), a.me(r), r.PathValue("id"), user)
			if err == nil {
				a.channelsChanged(r, user)
			}
			a.reply(w, http.StatusNoContent, nil, err)
		}
	}
	mux.HandleFunc("PUT /api/channels/{id}/members/{user}", access(ch.Add))
	mux.HandleFunc("DELETE /api/channels/{id}/members/{user}", access(ch.Remove))
}

// channelsChanged ends the user's call in a channel they are no longer in, and has their app fetch their channels again.
func (a *API) channelsChanged(r *http.Request, user string) {
	a.voice.DropBarred(context.WithoutCancel(r.Context()), user)
	a.fetchChannels([]string{user})
}

// tellChannel has the apps of those in the channel fetch their channels again.
func (a *API) tellChannel(r *http.Request, id string) {
	a.hub.Publish(context.WithoutCancel(r.Context()), id, ws.Channels, struct{}{}, "")
}

// fetchChannels has the users' apps fetch their channels again.
func (a *API) fetchChannels(users []string) {
	for _, u := range users {
		a.hub.ToUser(u, ws.Channels, struct{}{})
	}
}

// me is the signed-in user's id: Protect let only them through to these routes.
func (a *API) me(r *http.Request) string {
	u, _, _ := a.acc.User(r)
	return u.ID
}

// reply answers v with status, or err; a nil v is no content.
func (a *API) reply(w http.ResponseWriter, status int, v any, err error) {
	switch {
	case err != nil:
		a.fail(w, err)
	case v == nil:
		w.WriteHeader(status)
	default:
		writeJSON(w, status, v)
	}
}

// nonNil is list, an empty one rather than nil, for the JSON.
func nonNil[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

// decode reads the JSON body into v, or answers why it can't: only application/json, as the accounts module's routes
// (a cross-site form can't send it), no unknown field.
func (a *API) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		a.fail(w, accountshttp.ErrBody)
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		e := *accountshttp.ErrBody
		e.Msg = "invalid JSON body: " + err.Error()
		a.fail(w, &e)
		return false
	}
	return true
}
