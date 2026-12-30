package http

import (
	"context"
	"net/http"

	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/messages"
	"github.com/kipit-labs/kipitchat/internal/usecase/push"
)

// mountMessages serves a channel's messages, unreads and the socket. Each write goes to the channel's people
// online, the writer's other tabs included; a new message's pushes are queued. The use cases tell who may do what.
func (a *API) mountMessages(mux *http.ServeMux, m *messages.Service, hub *ws.Hub, pushes *push.Service) {
	// publish sends an event even when the client that caused it went away.
	publish := func(r *http.Request, m domain.Message, t string, d any) {
		hub.Publish(context.WithoutCancel(r.Context()), m.ChannelID, t, d, "")
	}
	mux.HandleFunc("GET /api/channels/{id}/messages", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		out, err := m.History(r.Context(), a.me(r), r.PathValue("id"), q.Get("before"), q.Get("after"))
		a.reply(w, http.StatusOK, nonNil(out), err)
	})
	mux.HandleFunc("GET /api/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		out, err := m.Search(r.Context(), a.me(r), q.Get("in"), q.Get("q"), q.Get("before"))
		a.reply(w, http.StatusOK, nonNil(out), err)
	})
	send := func(w http.ResponseWriter, r *http.Request, in messages.Draft) {
		out, created, err := m.Send(r.Context(), a.me(r), r.PathValue("id"), in)
		status := http.StatusOK // sent before, with this nonce
		if err == nil && created {
			status = http.StatusCreated
			publish(r, out, ws.MessageNew, out)
			mentions(r, hub, out)
			pushes.Message(out.ID)
			m.Preview(out)
		}
		if err == nil {
			err = m.MayAnswer(r.Context(), a.me(r), out.ChannelID)
		}
		a.reply(w, status, out, err)
	}
	mux.HandleFunc("POST /api/channels/{id}/messages", func(w http.ResponseWriter, r *http.Request) {
		var in messages.Draft
		if a.decode(w, r, &in) {
			send(w, r, in)
		}
	})
	a.mountPictures(mux, m, send)
	mux.HandleFunc("PATCH /api/channels/{id}/messages/{msg}", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Body string }
		if !a.decode(w, r, &in) {
			return
		}
		out, err := m.Edit(r.Context(), a.me(r), r.PathValue("id"), r.PathValue("msg"), in.Body)
		if err == nil {
			publish(r, out, ws.MessageEdit, out)
			mentions(r, hub, out)
			m.Preview(out)
			err = m.MayAnswer(r.Context(), a.me(r), out.ChannelID)
		}
		a.reply(w, http.StatusOK, out, err)
	})
	mux.HandleFunc("DELETE /api/channels/{id}/messages/{msg}", func(w http.ResponseWriter, r *http.Request) {
		out, err := m.Delete(r.Context(), a.me(r), r.PathValue("id"), r.PathValue("msg"))
		if err == nil {
			publish(r, out, ws.MessageDelete, map[string]string{"id": out.ID, "channel_id": out.ChannelID,
				"community_id": out.CommunityID})
			mentions(r, hub, out)
		}
		a.reply(w, http.StatusNoContent, nil, err)
	})
	mux.HandleFunc("DELETE /api/channels/{id}/messages/{msg}/preview", func(w http.ResponseWriter, r *http.Request) {
		out, err := m.RemovePreview(r.Context(), a.me(r), r.PathValue("id"), r.PathValue("msg"))
		if err == nil {
			hub.Preview(context.WithoutCancel(r.Context()), out, nil)
		}
		a.reply(w, http.StatusNoContent, nil, err)
	})
	react := func(on bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			me, emoji := a.me(r), r.PathValue("emoji")
			out, changed, err := m.React(r.Context(), me, r.PathValue("id"), r.PathValue("msg"), emoji, on)
			if err == nil && changed {
				e := reactionEvent{ID: out.ID, ChannelID: out.ChannelID, CommunityID: out.CommunityID, On: on, Reaction: domain.Reaction{Emoji: emoji, UserID: me}}
				for _, x := range out.Reactions {
					if x.UserID == me {
						e.Name = x.Name
					}
				}
				publish(r, out, ws.MessageReact, e)
			}
			a.reply(w, http.StatusNoContent, nil, err)
		}
	}
	mux.HandleFunc("PUT /api/channels/{id}/messages/{msg}/reactions/{emoji}", react(true))
	mux.HandleFunc("DELETE /api/channels/{id}/messages/{msg}/reactions/{emoji}", react(false))
	mux.HandleFunc("GET /api/unreads", func(w http.ResponseWriter, r *http.Request) {
		out, err := m.Unreads(r.Context(), a.me(r))
		a.reply(w, http.StatusOK, nonNil(out), err)
	})
	mux.HandleFunc("PUT /api/channels/{id}/read", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			LastReadID string `json:"last_read_id"`
		}
		if !a.decode(w, r, &in) {
			return
		}
		me := a.me(r)
		out, err := m.MarkRead(r.Context(), me, r.PathValue("id"), in.LastReadID)
		if err == nil {
			hub.ToUser(me, ws.Read, out) // the other tabs and devices
		}
		a.reply(w, http.StatusOK, out, err)
	})
	mux.HandleFunc("PUT /api/channels/{id}/notify", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Level domain.NotifyLevel }
		if a.decode(w, r, &in) {
			a.reply(w, http.StatusNoContent, nil, m.SetNotify(r.Context(), a.me(r), r.PathValue("id"), in.Level))
		}
	})
	mux.HandleFunc("GET /api/ws", func(w http.ResponseWriter, r *http.Request) {
		u, _, _ := a.acc.User(r)
		if err := hub.Serve(w, r, u.ID, a.acc.SessionToken(r)); err != nil {
			a.fail(w, err)
		}
	})
}

// reactionEvent is a MessageReact frame's data: what changed, so that frames out of order still add up.
type reactionEvent struct {
	ID          string `json:"id"`
	ChannelID   string `json:"channel_id"`
	CommunityID string `json:"community_id"`
	On          bool   `json:"on"`
	domain.Reaction
}

// mentionEvent is a Mention frame's data.
type mentionEvent struct {
	CommunityID string `json:"community_id"`
	ChannelID   string `json:"channel_id"`
	MessageID   string `json:"message_id"`
	On          bool   `json:"on"`
}

// mentions tells each person a write newly mentions, or no longer does, on their own sockets: their mention count in
// the channel changes, if they read it before the message. Someone taken out since is told nothing.
func mentions(r *http.Request, hub *ws.Hub, m domain.Message) {
	ctx := context.WithoutCancel(r.Context())
	hub.PublishTo(ctx, m.ChannelID, ws.Mention, mentionEvent{m.CommunityID, m.ChannelID, m.ID, true}, m.Mentioned)
	hub.PublishTo(ctx, m.ChannelID, ws.Mention, mentionEvent{m.CommunityID, m.ChannelID, m.ID, false}, m.Unmentioned)
}

// removed tells the community's members, and the one who left, was kicked or banned, that they are out: their app
// leaves the community at once, the hub sends them nothing more of it, and their call in it ends.
func (a *API) removed(r *http.Request, community, user string) {
	a.voice.DropMember(community, user)
	d := map[string]string{"community_id": community, "user_id": user}
	a.hub.Publish(context.WithoutCancel(r.Context()), community, ws.MemberRemove, d, "")
	a.hub.ToUser(user, ws.MemberRemove, d)
}
