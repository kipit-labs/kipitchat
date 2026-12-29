package main

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

type message struct {
	ID          string
	ChannelID   string `json:"channel_id"`
	CommunityID string `json:"community_id"`
	AuthorID    string `json:"author_id"`
	AuthorName  string `json:"author_name"`
	Body        string
	EditedAt    *string `json:"edited_at"`
	ReplyTo     *struct {
		ID, Body string
		Deleted  bool
	} `json:"reply_to"`
}

// general is the community's first channel, "general", as c sees it.
func general(t *testing.T, c *client, id string) string {
	t.Helper()
	var got community
	want(t, "community", c.do("GET", "/api/communities/"+id, nil, &got), http.StatusOK)
	return got.Channels[0].ID
}

// say has c send body in channel, replying to reply ("" for none).
func say(t *testing.T, c *client, channel, body, reply string) message {
	t.Helper()
	var m message
	want(t, "send "+body, c.do("POST", "/api/channels/"+channel+"/messages", map[string]string{"nonce": ids.New(), "body": body,
		"reply_to": reply}, &m), http.StatusCreated)
	return m
}

func history(t *testing.T, c *client, channel, query string) []message {
	t.Helper()
	var ms []message
	want(t, "history", c.do("GET", "/api/channels/"+channel+"/messages"+query, nil, &ms), http.StatusOK)
	return ms
}

// Members send, reply, edit their own and delete theirs; admins delete anyone's; a reply to a deleted message says
// so; history comes 50 at a time, either way.
func TestJourneyMessages(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	path := "/api/channels/" + gen + "/messages"

	hello := say(t, p.member, gen, "  hello **all**  ", "")
	if hello.Body != "hello **all**" || hello.AuthorID != p.memberID || hello.AuthorName != "Member" || hello.CommunityID != p.id {
		t.Fatalf("sent %+v", hello)
	}
	// Sent again after a network failure, with its nonce: the same message.
	nonce := ids.New()
	var first, again message
	want(t, "send", p.admin.do("POST", path, map[string]string{"nonce": nonce, "body": "once"}, &first), http.StatusCreated)
	want(t, "send again", p.admin.do("POST", path, map[string]string{"nonce": nonce, "body": "once"}, &again), http.StatusOK)
	if again.ID != first.ID {
		t.Errorf("resent as %s, sent as %s", again.ID, first.ID)
	}
	reply := say(t, p.owner, gen, "welcome", hello.ID)
	if reply.ReplyTo == nil || reply.ReplyTo.ID != hello.ID || reply.ReplyTo.Body != "hello **all**" {
		t.Errorf("reply = %+v", reply.ReplyTo)
	}

	var edited message
	want(t, "edit someone else's", p.owner.do("PATCH", path+"/"+hello.ID, map[string]string{"body": "x"}, nil), http.StatusForbidden,
		"not_allowed")
	want(t, "edit", p.member.do("PATCH", path+"/"+hello.ID, map[string]string{"body": "hello everyone"}, &edited), http.StatusOK)
	if edited.Body != "hello everyone" || edited.EditedAt == nil {
		t.Errorf("edited = %+v", edited)
	}
	want(t, "a member deletes the admin's", p.member.do("DELETE", path+"/"+first.ID, nil, nil), http.StatusForbidden, "not_allowed")
	want(t, "the admin deletes the member's", p.admin.do("DELETE", path+"/"+hello.ID, nil, nil), http.StatusNoContent)
	want(t, "the author deletes theirs", p.admin.do("DELETE", path+"/"+first.ID, nil, nil), http.StatusNoContent)
	want(t, "delete twice", p.admin.do("DELETE", path+"/"+first.ID, nil, nil), http.StatusNotFound, "not_found")
	want(t, "edit deleted", p.admin.do("PATCH", path+"/"+first.ID, map[string]string{"body": "x"}, nil), http.StatusNotFound, "not_found")
	want(t, "reply to deleted", p.owner.do("POST", path, map[string]string{"nonce": ids.New(), "body": "x", "reply_to": hello.ID}, nil),
		http.StatusNotFound, "not_found")
	ms := history(t, p.member, gen, "")
	if len(ms) != 1 || ms[0].ID != reply.ID || !ms[0].ReplyTo.Deleted || ms[0].ReplyTo.Body != "" {
		t.Fatalf("after deletes: %+v", ms)
	}

	want(t, "too long", p.member.do("POST", path, map[string]string{"nonce": ids.New(), "body": strings.Repeat("é", 4001)}, nil),
		http.StatusBadRequest, "invalid_message")
	want(t, "blank", p.member.do("POST", path, map[string]string{"nonce": ids.New(), "body": " "}, nil), http.StatusBadRequest,
		"invalid_message")
	want(t, "no nonce", p.member.do("POST", path, map[string]string{"body": "x"}, nil), http.StatusBadRequest, "invalid")
	want(t, "longest", p.member.do("POST", path, map[string]string{"nonce": ids.New(), "body": strings.Repeat("é", 4000)}, nil),
		http.StatusCreated)
	for range 3 {
		say(t, p.member, gen, "more", "")
	}
	r := p.member.do("POST", path, map[string]string{"nonce": ids.New(), "body": "sixth in 5 s"}, nil)
	want(t, "sixth in 5 seconds", r, http.StatusTooManyRequests, "rate_limited")
	if !strings.Contains(r.String(), `"retry_after"`) {
		t.Errorf("no retry_after: %s", r)
	}

	// Pages of 50, oldest first, going up with before and down with after.
	var ch struct{ ID string }
	want(t, "channel", p.owner.do("POST", "/api/channels", map[string]string{"community_id": p.id, "kind": "text", "name": "log"}, &ch),
		http.StatusCreated)
	var sent []message
	for range 55 { // past the rate limit: straight into the store
		m := domain.Message{ID: ids.New(), ChannelID: ch.ID, AuthorID: p.ownerID, Nonce: ids.New(), Body: "m"}
		if _, err := p.app.st.CreateMessage(context.Background(), m, nil); err != nil {
			t.Fatal(err)
		}
		sent = append(sent, message{ID: m.ID})
	}
	page := history(t, p.member, ch.ID, "")
	if len(page) != 50 || page[0].ID != sent[5].ID || page[49].ID != sent[54].ID {
		t.Fatalf("newest: %d", len(page))
	}
	if up := history(t, p.member, ch.ID, "?before="+page[0].ID); len(up) != 5 || up[0].ID != sent[0].ID {
		t.Errorf("before: %d", len(up))
	}
	if down := history(t, p.member, ch.ID, "?after="+sent[50].ID); len(down) != 4 || down[0].ID != sent[51].ID {
		t.Errorf("after: %d", len(down))
	}
	want(t, "before and after", p.member.do("GET", "/api/channels/"+ch.ID+"/messages?before=a&after=b", nil, nil), http.StatusBadRequest)
	var voice struct{ ID string }
	want(t, "voice", p.owner.do("POST", "/api/channels", map[string]string{"community_id": p.id, "kind": "voice", "name": "v"}, &voice),
		http.StatusCreated)
	want(t, "a voice channel's messages", p.member.do("GET", "/api/channels/"+voice.ID+"/messages", nil, nil), http.StatusNotFound)
}

// Outsiders, the banned and the kicked are told a channel's messages don't exist, whatever they ask; ids of another
// community's messages and channels, used under this one's path, in a reply or over the socket, are not found
// either, and change nothing there.
func TestJourneyMessagesIDOR(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	ours := say(t, p.member, gen, "ours", "")
	path := "/api/channels/" + gen + "/messages"
	for who, c := range map[string]*client{"outsider": p.outsider, "banned": p.banned, "kicked": p.kicked} {
		for _, r := range []struct {
			method, path string
			body         any
		}{{"GET", path, nil}, {"POST", path, map[string]string{"nonce": ids.New(), "body": "x"}},
			{"PATCH", path + "/" + ours.ID, map[string]string{"body": "x"}}, {"DELETE", path + "/" + ours.ID, nil}} {
			want(t, who+" "+r.method, c.do(r.method, r.path, r.body, nil), http.StatusNotFound, "not_found")
		}
	}

	// The outsider's own community, B, which A's owner isn't in.
	var b community
	want(t, "B", p.outsider.do("POST", "/api/communities", map[string]string{"name": "B"}, &b), http.StatusCreated)
	bGen := general(t, p.outsider, b.ID)
	theirs := say(t, p.outsider, bGen, "theirs", "")
	bPath := "/api/channels/" + bGen + "/messages"
	for name, r := range map[string]struct {
		method, path string
		body         any
	}{
		"B's history":                   {"GET", bPath, nil},
		"send in B":                     {"POST", bPath, map[string]string{"nonce": ids.New(), "body": "x"}},
		"edit B's under B":              {"PATCH", bPath + "/" + theirs.ID, map[string]string{"body": "x"}},
		"delete B's under B":            {"DELETE", bPath + "/" + theirs.ID, nil},
		"edit B's under A's channel":    {"PATCH", path + "/" + theirs.ID, map[string]string{"body": "x"}},
		"delete B's under A's channel":  {"DELETE", path + "/" + theirs.ID, nil},
		"reply in A to B's":             {"POST", path, map[string]string{"nonce": ids.New(), "body": "x", "reply_to": theirs.ID}},
		"delete A's under B's channel":  {"DELETE", bPath + "/" + ours.ID, nil},
		"edit A's under B's channel":    {"PATCH", bPath + "/" + ours.ID, map[string]string{"body": "x"}},
		"reply in B to A's (B's owner)": {"POST", bPath, map[string]string{"nonce": ids.New(), "body": "x", "reply_to": ours.ID}},
	} {
		c := p.owner
		if strings.HasSuffix(name, "(B's owner)") {
			c = p.outsider
		}
		want(t, name, c.do(r.method, r.path, r.body, nil), http.StatusNotFound, "not_found")
	}
	s := p.owner.socket()
	s.send(`{"t":"typing","d":{"channel_id":"` + bGen + `"}}`)
	var e map[string]string
	s.expect("error", &e)
	if e["code"] != "not_found" {
		t.Errorf("typing in B: %v", e)
	}
	if ms := history(t, p.outsider, bGen, ""); len(ms) != 1 || ms[0].Body != "theirs" || ms[0].EditedAt != nil {
		t.Errorf("B's messages = %+v", ms)
	}
	if ms := history(t, p.member, gen, ""); len(ms) != 1 || ms[0].Body != "ours" || ms[0].EditedAt != nil {
		t.Errorf("A's messages = %+v", ms)
	}
}
