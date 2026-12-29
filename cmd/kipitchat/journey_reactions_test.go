package main

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
	"github.com/kipit-labs/kipitchat/internal/domain"
)

func reactionPath(channel, msg, emoji string) string {
	return "/api/channels/" + channel + "/messages/" + msg + "/reactions/" + url.PathEscape(emoji)
}

// A reaction shows to everyone in the channel as it comes and goes, once however often it is sent, pushes nothing and
// marks nothing unread; the others are told there is no such message.
func TestJourneyReactions(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	m := say(t, p.owner, gen, "plums!", "")
	read(t, p.member, gen, m.ID)
	path := reactionPath(gen, m.ID, "❤️")
	s := p.owner.socket()
	mine := userID(t, p.member)

	for _, how := range []struct {
		method string
		on     bool
	}{{"PUT", true}, {"DELETE", false}} {
		for range 2 {
			want(t, how.method, p.member.do(how.method, path, nil, nil), http.StatusNoContent)
		}
		var e struct {
			ID, Emoji, Name string
			ChannelID       string `json:"channel_id"`
			CommunityID     string `json:"community_id"`
			UserID          string `json:"user_id"`
			On              bool
		}
		s.expect(ws.MessageReact, &e)
		if e.ID != m.ID || e.Emoji != "❤️" || e.Name == "" || e.ChannelID != gen || e.CommunityID != p.id || e.UserID != mine || e.On != how.on {
			t.Errorf("%s: %+v", how.method, e)
		}
		var ms []domain.Message
		want(t, "messages", p.owner.do("GET", "/api/channels/"+gen+"/messages", nil, &ms), http.StatusOK)
		if on := len(ms[0].Reactions) == 1 && ms[0].Reactions[0] == (domain.Reaction{Emoji: "❤️", UserID: mine, Name: e.Name}); on != how.on {
			t.Errorf("%s: %+v", how.method, ms[0].Reactions)
		}
	}
	if fs := framesBefore(t, p.owner, s, gen); len(fs) != 0 { // the same again told no one, nor changed any unread
		t.Errorf("then %+v", fs)
	}
	want(t, "react", p.member.do("PUT", path, nil, nil), http.StatusNoContent)
	if u, _ := unreadIn(t, p.owner, gen); u.Unread || u.Mentions != 0 {
		t.Errorf("unread %+v", u)
	}
	want(t, "no such emoji", p.member.do("PUT", reactionPath(gen, m.ID, "x"), nil, nil), http.StatusBadRequest, "invalid_reaction")
	want(t, "a stranger", p.outsider.do("PUT", path, nil, nil), http.StatusNotFound)
	want(t, "a stranger takes back", p.outsider.do("DELETE", path, nil, nil), http.StatusNotFound)
}
