package main

import (
	"net/http"
	"slices"
	"testing"

	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
	"github.com/kipit-labs/kipitchat/internal/domain"
)

func conversations(t *testing.T, c *client) []domain.Direct {
	t.Helper()
	var out []domain.Direct
	want(t, "conversations", c.do("GET", "/api/directs", nil, &out), http.StatusOK)
	return out
}

// Two friends write to each other: live, each message unread as a mention and pushed, its author the title; no one else
// sees a thing. Friends no more, they read it still and write nothing.
func TestJourneyDirects(t *testing.T) {
	t.Parallel()
	w := connected(t)
	ana, bo, cy := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo"), w.signIn("sub-cy", "Cy")
	if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.pull()
	anaID, boID, cyID := me(t, ana).ID, me(t, bo).ID, me(t, cy).ID
	if ds := conversations(t, ana); len(ds) != 1 || ds[0].UserID != boID || ds[0].ChannelID != "" || !ds[0].Friends || !ds[0].Joined {
		t.Fatalf("ana's, nothing written = %+v", ds)
	}
	want(t, "not a friend", ana.do("PUT", "/api/directs/"+cyID, nil, nil), http.StatusForbidden, "not_friends")
	want(t, "no one", ana.do("PUT", "/api/directs/nobody", nil, nil), http.StatusForbidden, "not_friends")
	want(t, "yourself", ana.do("PUT", "/api/directs/"+anaID, nil, nil), http.StatusForbidden, "not_friends")

	var d, same domain.Direct
	want(t, "open", ana.do("PUT", "/api/directs/"+boID, nil, &d), http.StatusOK)
	want(t, "open, the other side", bo.do("PUT", "/api/directs/"+anaID, nil, &same), http.StatusOK)
	if d.ChannelID == "" || d.Name != "Bo" || same.ChannelID != d.ChannelID || same.Name != "Ana" {
		t.Fatalf("opened %+v and %+v", d, same)
	}

	phone := "https://web.push.apple.com/bo"
	subscribe(t, bo, phone)
	anas, bos, cys := ana.socket(), bo.socket(), cy.socket()
	hi := say(t, ana, d.ChannelID, "hi @everyone", "")
	if hi.CommunityID != "" || hi.AuthorName != "Ana" {
		t.Errorf("sent %+v", hi)
	}
	var got message
	if bos.expect(ws.MessageNew, &got); got.ID != hi.ID {
		t.Errorf("bo got %+v", got)
	}
	anas.expect(ws.MessageNew, nil)
	if got := w.app.sentPushes(); len(got) != 1 || got[0].endpoint != phone || got[0].Title != "Ana" || got[0].URL != "/d/"+d.ChannelID {
		t.Errorf("pushed %+v", got)
	}
	say(t, ana, d.ChannelID, "there?", "")
	bos.expect(ws.MessageNew, nil)
	if u, ok := unreadIn(t, bo, d.ChannelID); !ok || !u.Unread || u.Mentions != 2 {
		t.Errorf("bo's unread = %+v, %v", u, ok)
	}
	if u, _ := unreadIn(t, ana, d.ChannelID); u.Unread || u.Mentions != 0 {
		t.Errorf("ana's own = %+v", u)
	}
	bos.send(`{"t":"typing","d":{"channel_id":"` + d.ChannelID + `"}}`)
	anas.expect(ws.MessageNew, nil)
	anas.expect(ws.Typing, nil)
	if ds := conversations(t, bo); len(ds) != 1 || ds[0].ChannelID != d.ChannelID || ds[0].LastMessageID == "" {
		t.Errorf("bo's = %+v", ds)
	}

	path := "/api/channels/" + d.ChannelID
	want(t, "cy reads", cy.do("GET", path+"/messages", nil, nil), http.StatusNotFound, "not_found")
	want(t, "cy writes", cy.do("POST", path+"/messages", map[string]string{"nonce": "x", "body": "x"}, nil), http.StatusNotFound, "not_found")
	want(t, "cy deletes", cy.do("DELETE", path+"/messages/"+hi.ID, nil, nil), http.StatusNotFound, "not_found")
	want(t, "cy follows", cy.do("PUT", path+"/notify", map[string]string{"level": "all"}, nil), http.StatusNotFound, "not_found")
	want(t, "bo renames the channel", bo.do("PATCH", path, map[string]string{"name": "ours"}, nil), http.StatusNotFound, "not_found")
	want(t, "bo deletes the channel", bo.do("DELETE", path, nil, nil), http.StatusNotFound, "not_found")
	want(t, "bo deletes ana's", bo.do("DELETE", path+"/messages/"+hi.ID, nil, nil), http.StatusForbidden, "not_allowed")
	if _, ok := unreadIn(t, cy, d.ChannelID); ok || len(conversations(t, cy)) != 0 {
		t.Error("cy sees the conversation")
	}
	cys.send(`{"t":"nope"}`)
	cys.expect(ws.Error, nil) // the first event cy gets

	want(t, "mute", bo.do("PUT", path+"/notify", map[string]string{"level": "none"}, nil), http.StatusNoContent)
	_ = w.app.titles()
	say(t, ana, d.ChannelID, "muted", "")
	if got := w.app.titles(); len(got) != 0 {
		t.Errorf("muted: %v", got)
	}

	want(t, "unfriend", bo.do("DELETE", "/api/social/friends/"+anaID, nil, nil), http.StatusNoContent)
	want(t, "ana writes on", ana.do("POST", path+"/messages", map[string]string{"nonce": "y", "body": "why?"}, nil), http.StatusForbidden, "not_friends")
	if ds := conversations(t, ana); len(ds) != 1 || ds[0].Friends {
		t.Errorf("friends no more = %+v", ds)
	}
	if ms := history(t, ana, d.ChannelID, ""); len(ms) != 3 {
		t.Errorf("history = %+v", ms)
	}
}

// Leaving kipitchat takes one's messages from the conversation, and the other is told; coming back finds it again.
func TestJourneyDirectsLeaving(t *testing.T) {
	t.Parallel()
	w := connected(t)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.pull()
	boID := me(t, bo).ID
	var d domain.Direct
	want(t, "open", ana.do("PUT", "/api/directs/"+boID, nil, &d), http.StatusOK)
	say(t, ana, d.ChannelID, "mine", "")
	say(t, bo, d.ChannelID, "bo's", "")
	anas := ana.socket()
	want(t, "bo leaves", bo.do("DELETE", "/api/me", map[string]string{"password": ""}, nil), http.StatusNoContent)
	var gone struct {
		UserID string `json:"user_id"`
		Erased bool
	}
	if anas.expect(ws.MemberRemove, &gone); gone.UserID != boID || !gone.Erased {
		t.Errorf("ana told %+v", gone)
	}
	bodies := func(c *client) (out []string) {
		for _, m := range history(t, c, d.ChannelID, "") {
			out = append(out, m.Body)
		}
		return out
	}
	if got := bodies(ana); !slices.Equal(got, []string{"mine"}) {
		t.Errorf("left of it: %v", got)
	}
	if ds := conversations(t, ana); len(ds) != 1 || ds[0].Joined || !ds[0].Friends {
		t.Errorf("bo gone = %+v", ds)
	}
	bo = w.signInFrom(&clienttest.User{Subject: "sub-bo"})
	if got := bodies(bo); !slices.Equal(got, []string{"mine"}) {
		t.Errorf("bo back reads %v", got)
	}
}

// Without kipitid there are no friends, so no conversation.
func TestJourneyDirectsWithoutKipitid(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	adm := app.setUp(t)
	bo := app.join(t, adm, "bo@kipitchat.test", "Bo")
	if ds := conversations(t, adm); len(ds) != 0 {
		t.Errorf("conversations = %+v", ds)
	}
	want(t, "open", adm.do("PUT", "/api/directs/"+me(t, bo).ID, nil, nil), http.StatusForbidden, "not_friends")
}
