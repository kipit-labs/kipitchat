package main

import (
	"net/http"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
)

type unread struct {
	CommunityID string `json:"community_id"`
	ChannelID   string `json:"channel_id"`
	LastReadID  string `json:"last_read_id"`
	Unread      bool
	Mentions    int
	Notify      string
}

type mentionEvent struct {
	CommunityID string `json:"community_id"`
	ChannelID   string `json:"channel_id"`
	MessageID   string `json:"message_id"`
	On          bool
}

// unreadIn is c's unread in channel, from GET /api/unreads; ok is false when the channel isn't listed.
func unreadIn(t *testing.T, c *client, channel string) (u unread, ok bool) {
	t.Helper()
	var all []unread
	want(t, "unreads", c.do("GET", "/api/unreads", nil, &all), http.StatusOK)
	for _, u := range all {
		if u.ChannelID == channel {
			return u, true
		}
	}
	return unread{}, false
}

// read has c read channel up to msg.
func read(t *testing.T, c *client, channel, msg string) unread {
	t.Helper()
	var u unread
	want(t, "read", c.do("PUT", "/api/channels/"+channel+"/read", map[string]string{"last_read_id": msg}, &u), http.StatusOK)
	return u
}

// Mentions count until read, on each of the person's devices: @name, @everyone from an admin, a reply; an edit or a
// delete takes them back. Reading syncs the person's other sockets. Your own messages are read.
func TestJourneyUnreads(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	tab, phone := p.member.socket(), p.member.socket()

	first := say(t, p.owner, gen, "hello @Member", "")
	tab.expect(ws.MessageNew, nil)
	var ev mentionEvent
	tab.expect(ws.Mention, &ev)
	if ev != (mentionEvent{p.id, gen, first.ID, true}) {
		t.Errorf("mention = %+v", ev)
	}
	phone.expect(ws.MessageNew, nil)
	phone.expect(ws.Mention, nil)
	if u, _ := unreadIn(t, p.member, gen); !u.Unread || u.Mentions != 1 || u.CommunityID != p.id {
		t.Errorf("mentioned: %+v", u)
	}
	if u, _ := unreadIn(t, p.owner, gen); u.Unread || u.LastReadID != first.ID {
		t.Errorf("the owner's own message is unread: %+v", u)
	}

	say(t, p.member, gen, "@everyone hi", "") // a member's @everyone is text
	tab.expect(ws.MessageNew, nil)
	phone.expect(ws.MessageNew, nil)
	all := say(t, p.admin, gen, "@everyone listen", "")
	reply := say(t, p.owner, gen, "a reply", all.ID)
	for _, s := range []*socket{tab, phone} {
		s.expect(ws.MessageNew, nil)
		s.expect(ws.Mention, nil)
		s.expect(ws.MessageNew, nil)
	}
	if u, _ := unreadIn(t, p.member, gen); u.Mentions != 1 { // writing read the hello
		t.Errorf("after @everyone: %+v", u)
	}
	if u, _ := unreadIn(t, p.admin, gen); u.Mentions != 1 || !u.Unread {
		t.Errorf("the admin, replied to: %+v", u)
	}

	var edited message
	want(t, "edit", p.owner.do("PATCH", "/api/channels/"+gen+"/messages/"+first.ID, map[string]string{"body": "hello"}, &edited),
		http.StatusOK)
	tab.expect(ws.MessageEdit, nil)
	tab.expect(ws.Mention, &ev)
	if ev.On || ev.MessageID != first.ID {
		t.Errorf("unmention = %+v", ev)
	}
	phone.expect(ws.MessageEdit, nil)
	phone.expect(ws.Mention, nil)
	if u, _ := unreadIn(t, p.member, gen); u.Mentions != 1 {
		t.Errorf("after the edit of a message read: %+v", u)
	}

	if u := read(t, p.member, gen, reply.ID); u.Unread || u.Mentions != 0 || u.LastReadID != reply.ID {
		t.Errorf("read: %+v", u)
	}
	var synced unread
	tab.expect(ws.Read, &synced)
	if synced.LastReadID != reply.ID || synced.ChannelID != gen {
		t.Errorf("synced = %+v", synced)
	}
	phone.expect(ws.Read, nil)
	if u := read(t, p.member, gen, first.ID); u.LastReadID != reply.ID {
		t.Errorf("reading back moved it: %+v", u)
	}
	tab.expect(ws.Read, nil)

	last := say(t, p.admin, gen, "@Member last", "")
	tab.expect(ws.MessageNew, nil)
	tab.expect(ws.Mention, nil)
	want(t, "delete", p.admin.do("DELETE", "/api/channels/"+gen+"/messages/"+last.ID, nil, nil), http.StatusNoContent)
	tab.expect(ws.MessageDelete, nil)
	tab.expect(ws.Mention, &ev)
	if u, _ := unreadIn(t, p.member, gen); u.Unread || u.Mentions != 0 || ev.On {
		t.Errorf("a deleted message is unread: %+v, %+v", u, ev)
	}
}

// Reading, and unreads, are a member's: outsiders, the banned and the kicked get not found and no unreads of the
// community; a channel or message of another community, or a voice channel, is not found. Kicked, a member's
// unreads there are forgotten: back, they start afresh.
func TestJourneyUnreadsAccess(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	m := say(t, p.owner, gen, "@Member hi", "")
	var b community
	want(t, "other community", p.outsider.do("POST", "/api/communities", map[string]string{"name": "Other"}, &b), http.StatusCreated)
	bGen := general(t, p.outsider, b.ID)
	bMsg := say(t, p.outsider, bGen, "theirs", "")
	var voice struct{ ID string }
	want(t, "voice", p.owner.do("POST", "/api/channels", map[string]string{"community_id": p.id, "kind": "voice", "name": "talk"}, &voice),
		http.StatusCreated)

	for _, c := range []*client{p.outsider, p.banned, p.kicked} {
		want(t, "read, not a member", c.do("PUT", "/api/channels/"+gen+"/read", map[string]string{"last_read_id": m.ID}, nil),
			http.StatusNotFound, "not_found")
		if _, ok := unreadIn(t, c, gen); ok {
			t.Error("an outsider has unreads of the community")
		}
	}
	for what, r := range map[string][2]string{
		"another community's channel":         {bGen, bMsg.ID},
		"another community's message":         {gen, bMsg.ID},
		"its message under another's channel": {bGen, m.ID},
		"a voice channel":                     {voice.ID, m.ID},
		"no message":                          {gen, ""},
		"no such message":                     {gen, "01JDZ0000000000000000000ZW"},
	} {
		want(t, what, p.admin.do("PUT", "/api/channels/"+r[0]+"/read", map[string]string{"last_read_id": r[1]}, nil),
			http.StatusNotFound, "not_found")
	}
	if u, ok := unreadIn(t, p.outsider, bGen); !ok || u.LastReadID != bMsg.ID {
		t.Errorf("B's unread changed: %+v", u)
	}
	want(t, "unknown field", p.member.do("PUT", "/api/channels/"+gen+"/read", map[string]string{"id": m.ID}, nil),
		http.StatusBadRequest)

	for _, c := range []*client{p.outsider, p.banned, p.kicked} {
		want(t, "channel notify, not a member", c.do("PUT", "/api/channels/"+gen+"/notify", map[string]string{"level": "all"}, nil),
			http.StatusNotFound, "not_found")
		want(t, "community notify, not a member", c.do("PUT", "/api/communities/"+p.id+"/notify", map[string]string{"level": "all"}, nil),
			http.StatusNotFound, "not_found")
	}
	want(t, "another community's channel", p.admin.do("PUT", "/api/channels/"+bGen+"/notify", map[string]string{"level": "none"}, nil),
		http.StatusNotFound, "not_found")
	want(t, "another community", p.admin.do("PUT", "/api/communities/"+b.ID+"/notify", map[string]string{"level": "none"}, nil),
		http.StatusNotFound, "not_found")
	want(t, "a voice channel's", p.admin.do("PUT", "/api/channels/"+voice.ID+"/notify", map[string]string{"level": "none"}, nil),
		http.StatusNotFound, "not_found")
	want(t, "a level that isn't", p.member.do("PUT", "/api/channels/"+gen+"/notify", map[string]string{"level": "loud"}, nil),
		http.StatusBadRequest, "invalid_notify_level")
	want(t, "the community's from a channel", p.member.do("PUT", "/api/communities/"+p.id+"/notify", map[string]string{"level": ""}, nil),
		http.StatusBadRequest, "invalid_notify_level")
	want(t, "channel notify", p.member.do("PUT", "/api/channels/"+gen+"/notify", map[string]string{"level": "all"}, nil), http.StatusNoContent)
	want(t, "community notify", p.member.do("PUT", "/api/communities/"+p.id+"/notify", map[string]string{"level": "none"}, nil),
		http.StatusNoContent)
	var c community
	want(t, "community", p.member.do("GET", "/api/communities/"+p.id, nil, &c), http.StatusOK)
	if u, _ := unreadIn(t, p.member, gen); u.Notify != "all" || c.Notify != "none" {
		t.Errorf("levels: channel %q, community %q", u.Notify, c.Notify)
	}
	var members []map[string]any
	want(t, "members", p.owner.do("GET", "/api/communities/"+p.id+"/members", nil, &members), http.StatusOK)
	for _, m := range members {
		if _, ok := m["notify"]; ok {
			t.Errorf("a member's level shows to others: %v", m)
		}
	}

	read(t, p.member, gen, m.ID)
	say(t, p.owner, gen, "@Member again", "")
	want(t, "kick", p.owner.do("DELETE", "/api/communities/"+p.id+"/members/"+p.memberID, nil, nil), http.StatusNoContent)
	joins(t, p.member, newInvite(t, p.owner, p.id, map[string]int{}).Code)
	want(t, "community", p.member.do("GET", "/api/communities/"+p.id, nil, &c), http.StatusOK)
	if u, _ := unreadIn(t, p.member, gen); u.LastReadID != "" || u.Mentions != 0 || !u.Unread || u.Notify != "" || c.Notify != "mentions" {
		t.Errorf("back after a kick: %+v, community level %q", u, c.Notify)
	}
}
