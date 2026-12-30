package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social"
	"github.com/kipit-labs/kipitid/social/socialtest"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
	"github.com/kipit-labs/kipitchat/internal/domain"
)

func block(t *testing.T, c *client, id string) {
	t.Helper()
	want(t, "block", c.do("PUT", "/api/social/blocks/"+id, nil, nil), http.StatusNoContent)
}

// framesBefore are the frames s got before c's own next message in channel, message.new left out.
func framesBefore(t *testing.T, c *client, s *socket, channel string) (out []frame) {
	t.Helper()
	mark := say(t, c, channel, "mark", "")
	for {
		f := s.next()
		var m message
		_ = json.Unmarshal(f.D, &m)
		if f.T == ws.MessageNew && m.ID == mark.ID {
			return out
		}
		if f.T != ws.MessageNew {
			out = append(out, f)
		}
	}
}

// Every read of someone respects a block between them, notifications, pushes and the socket's frames included.
func TestBlockedReads(t *testing.T) {
	t.Parallel()
	socialtest.RunBlocked(t, func(t *testing.T) socialtest.BlockedFixture {
		w := connected(t)
		var club community
		owner := w.signIn("sub-owner", "Owner")
		want(t, "create", owner.do("POST", "/api/communities", map[string]string{"name": "Club"}, &club), http.StatusCreated)
		gen, code := general(t, owner, club.ID), newInvite(t, owner, club.ID, map[string]int{}).Code
		people, own, subjects, posts := map[string]*client{}, map[string]string{}, map[string]string{}, map[string]string{}
		get := func(path string) func(viewer, other string) string {
			return func(viewer, other string) string {
				r := people[viewer].do("GET", strings.ReplaceAll(path, "{id}", other), nil, nil)
				// Their id at kipitid is one more of their ids, which the comparison takes for the same.
				return fmt.Sprint(r.status, " ", strings.ReplaceAll(r.String(), `"`+subjects[other]+`"`, `"`+other+`"`))
			}
		}
		// mentioned has other mention viewer, and says what see makes of it.
		mentioned := func(see func(viewer, other string) string) func(viewer, other string) string {
			return func(viewer, other string) string {
				var name string
				for _, m := range history(t, people[viewer], gen, "") {
					if m.AuthorID == viewer {
						name = m.AuthorName
					}
				}
				say(t, people[other], gen, "hello @"+name, "")
				return see(viewer, other)
			}
		}
		return socialtest.BlockedFixture{
			NewPerson: func(name string, _ social.Visibility) string { // no one's visibility shows in kipitchat
				subject := fmt.Sprint("sub-", len(people))
				c := w.signIn(subject, name)
				id := userID(t, c)
				people[id], subjects[id] = c, subject
				joins(t, c, code)
				posts[id] = say(t, c, gen, "Hello all", "").ID
				var mine community
				want(t, "own", c.do("POST", "/api/communities", map[string]string{"name": "Own"}, &mine), http.StatusCreated)
				own[id] = general(t, c, mine.ID)
				subscribe(t, c, "https://web.push.apple.com/"+id)
				w.pull()
				return id
			},
			Befriend: func(a, b string) {
				if err := w.k.Befriend(subjects[a], subjects[b], true); err != nil {
					t.Fatal(err)
				}
				w.pull()
			},
			Block: func(blocker, blocked string) { block(t, people[blocker], blocked) },
			Reads: []socialtest.BlockedRead{
				{Name: "profile", Read: get("/api/social/people/{id}"), Names: true},
				{Name: "picture", Read: func(viewer, other string) string {
					return other + get("/api/social/people/{id}/picture?v=none")(viewer, other)
				}, Names: true},
				{Name: "friends", Read: get("/api/social/connections")},
				{Name: "conversations", Read: get("/api/directs")},
				{Name: "opening a conversation", Read: func(viewer, other string) string {
					var d domain.Direct
					r := people[viewer].do("PUT", "/api/directs/"+other, nil, &d)
					return fmt.Sprint(r.status, r.code(), d.UserID, d.Name)
				}},
				{Name: "calls", Read: func(viewer, other string) string {
					return get("/api/directs/voice")(viewer, other) + get("/api/directs")(viewer, other)
				}},
				// The page folds them, by the reader's own list of blocks.
				{Name: "messages", Names: true, Read: func(viewer, other string) (out string) {
					for _, m := range history(t, people[viewer], gen, "") {
						if m.AuthorID == other {
							out += m.AuthorID + m.AuthorName + m.Body
						}
					}
					return out
				}},
				{Name: "search", Names: true, Read: func(viewer, other string) (out string) {
					var ms []message
					want(t, "search", people[viewer].do("GET", "/api/search?q=hello&in="+club.ID, nil, &ms), http.StatusOK)
					for _, m := range ms {
						if m.AuthorID == other {
							out += m.AuthorID + m.AuthorName + m.Body
						}
					}
					return out
				}},
				// As the messages: the page leaves them out.
				{Name: "reactions", Names: true, Read: func(viewer, other string) (out string) {
					want(t, "react", people[other].do("PUT", reactionPath(gen, posts[viewer], "👍"), nil, nil), http.StatusNoContent)
					var ms []domain.Message
					want(t, "messages", people[viewer].do("GET", "/api/channels/"+gen+"/messages", nil, &ms), http.StatusOK)
					for _, m := range ms {
						for _, r := range m.Reactions {
							if m.ID == posts[viewer] && r.UserID == other {
								out += r.UserID + r.Name + r.Emoji
							}
						}
					}
					return out
				}},
				{Name: "members", Names: true, Read: func(viewer, other string) (out string) {
					var ms []domain.Member
					want(t, "members", people[viewer].do("GET", "/api/communities/"+club.ID+"/members", nil, &ms), http.StatusOK)
					for _, m := range ms {
						if m.UserID == other {
							out = fmt.Sprint(m.UserID, m.Name, m.Role)
						}
					}
					return out
				}},
				{Name: "unreads", Read: func(viewer, other string) string {
					read(t, people[viewer], gen, history(t, people[viewer], gen, "")[0].ID)
					last := history(t, people[viewer], gen, "")
					read(t, people[viewer], gen, last[len(last)-1].ID)
					return mentioned(func(viewer, other string) string {
						if u, _ := unreadIn(t, people[viewer], gen); u.Unread || u.Mentions > 0 {
							return fmt.Sprint(other, u.Unread, u.Mentions)
						}
						return ""
					})(viewer, other)
				}},
				{Name: "pushes", Read: func(viewer, other string) string {
					w.app.titles()
					return mentioned(func(viewer, _ string) (out string) {
						for _, p := range w.app.sentPushes() {
							if strings.HasSuffix(p.endpoint, viewer) { // not the other Zebulon's
								out += p.Title + p.Body
							}
						}
						return out
					})(viewer, other)
				}},
				{Name: "frames", Read: func(viewer, other string) string {
					s := people[viewer].socket()
					return mentioned(func(viewer, other string) (out string) {
						for _, f := range framesBefore(t, people[viewer], s, own[viewer]) {
							out += other + f.T
						}
						return out
					})(viewer, other)
				}},
				{Name: "a reply's frames", Read: func(viewer, other string) (out string) {
					s := people[viewer].socket()
					say(t, people[other], gen, "yes", posts[viewer])
					for _, f := range framesBefore(t, people[viewer], s, own[viewer]) {
						out += other + f.T
					}
					return out
				}},
			},
		}
	})
}

// Someone blocked while in a conversation, connected, sees exactly what being unfriended shows, at once and after: the
// frames, the conversation, each refusal, and a request that waits. Who blocked learns of it on their other tabs.
func TestJourneyBlockLooksLikeUnfriending(t *testing.T) {
	t.Parallel()
	w := connected(t)
	bo := w.signIn("sub-bo", "Bo")
	boID := me(t, bo).ID
	seen := map[string]string{}
	for _, how := range []string{"unfriended", "blocked"} {
		ana := w.signIn("sub-"+how, "Ana")
		if err := w.k.Befriend("sub-"+how, "sub-bo", true); err != nil {
			t.Fatal(err)
		}
		w.pull()
		anaID := me(t, ana).ID
		var d domain.Direct
		want(t, "open", ana.do("PUT", "/api/directs/"+boID, nil, &d), http.StatusOK)
		say(t, ana, d.ChannelID, "hi", "")
		mine := say(t, bo, d.ChannelID, "hello", "")
		say(t, bo, d.ChannelID, "there?", "")
		ownOf := func(c *client) string {
			var own community
			want(t, "own", c.do("POST", "/api/communities", map[string]string{"name": "Own"}, &own), http.StatusCreated)
			return general(t, c, own.ID)
		}
		bos, anas := ownOf(bo), ownOf(ana)
		s, tab := bo.socket(), ana.socket()

		if how == "blocked" {
			block(t, ana, boID)
		} else {
			want(t, "unfriend", ana.do("DELETE", "/api/social/friends/"+boID, nil, nil), http.StatusNoContent)
		}
		if got := framesBefore(t, ana, tab, anas); len(got) == 0 || got[0].T != ws.Friends {
			t.Errorf("ana's other tab was told %v", got)
		}
		var log []string
		note := func(v any) { log = append(log, fmt.Sprint(v)) }
		frames := func() {
			for _, f := range framesBefore(t, bo, s, bos) {
				note(f.T + string(f.D))
			}
		}
		frames()
		path := "/api/channels/" + d.ChannelID
		about := func() {
			note(bo.do("GET", "/api/social/people/"+anaID, nil, nil))
			note(bo.do("GET", "/api/social/connections", nil, nil))
			var ds []domain.Direct
			for _, x := range append(ds, conversations(t, bo)...) {
				if x.ChannelID == d.ChannelID {
					x.LastMessageID = ""
					note(x)
				}
			}
			for _, m := range history(t, bo, d.ChannelID, "") {
				note(m.AuthorName + m.Body)
			}
			u, _ := unreadIn(t, bo, d.ChannelID)
			note(fmt.Sprint(u.Unread, u.Mentions, u.Notify))
			note(bo.do("POST", path+"/messages", map[string]string{"nonce": how, "body": "why?"}, nil))
			note(bo.do("PATCH", path+"/messages/"+mine.ID, map[string]string{"body": "why?"}, nil))
			note(bo.do("PUT", "/api/directs/"+anaID, nil, nil))
			s.send(`{"t":"typing","d":{"channel_id":"` + d.ChannelID + `"}}`)
			s.send(`{"t":"voice.join","d":{"channel_id":"` + d.ChannelID + `"}}`)
			for range 2 {
				f := s.next()
				note(f.T + string(f.D))
			}
		}
		about()
		note(bo.do("PUT", "/api/social/friends/"+anaID, nil, nil))
		frames()
		note(bo.do("GET", "/api/social/people/"+anaID, nil, nil))
		note(bo.do("GET", "/api/social/connections", nil, nil))
		seen[how] = strings.NewReplacer(anaID, "ANA", "sub-"+how, "ANA", d.ChannelID, "DIRECT").Replace(strings.Join(log, "\n"))

		if how == "unfriended" {
			tab.expect(ws.Friends, nil) // the request
			want(t, "take it back", bo.do("DELETE", "/api/social/friends/"+anaID, nil, nil), http.StatusNoContent)
			continue
		}
		// The blocker: nothing of the request, and as little to write.
		if got := framesBefore(t, ana, tab, anas); len(got) != 0 {
			t.Errorf("ana was told %v", got)
		}
		if c := connections(t, ana); len(c.Incoming)+len(c.Friends)+len(c.Outgoing) != 0 {
			t.Errorf("ana's = %+v", c)
		}
		if u, _ := unreadIn(t, ana, d.ChannelID); u.Unread || u.Mentions != 0 {
			t.Errorf("ana's unread = %+v", u)
		}
		want(t, "ana writes", ana.do("POST", path+"/messages", map[string]string{"nonce": "x", "body": "x"}, nil), http.StatusForbidden, "not_friends")
		want(t, "ana asks", ana.do("PUT", "/api/social/friends/"+boID, nil, nil), http.StatusBadRequest, "unblock_first")
		if ms := history(t, ana, d.ChannelID, ""); len(ms) != 3 {
			t.Errorf("ana's history = %+v", ms)
		}
		var p social.Profile
		want(t, "bo's profile", ana.do("GET", "/api/social/people/"+boID, nil, &p), http.StatusOK)
		if p.Relation != social.RelationBlocked || p.User.Name != "Bo" {
			t.Errorf("bo to ana = %+v", p)
		}
		// Unblocked, nothing comes back, and Bo's request is gone, as declined.
		want(t, "unblock", ana.do("DELETE", "/api/social/blocks/"+boID, nil, nil), http.StatusNoContent)
		tab.expect(ws.Friends, nil)
		s.expect(ws.Friends, nil)
		if c := connections(t, bo); len(c.Outgoing)+len(c.Friends) != 0 {
			t.Errorf("bo's = %+v", c)
		}
	}
	if seen["blocked"] != seen["unfriended"] {
		t.Errorf("blocked, bo sees\n%s\n\nunfriended,\n%s", seen["blocked"], seen["unfriended"])
	}
}

// A block ends the call between the two at once, answered or ringing, and lets neither call again, in the words of an
// unfriending; in a community's voice channel both stay.
func TestJourneyBlockAndCalls(t *testing.T) {
	t.Parallel()
	kid := clienttest.NewKipitid(t, "kipitchat", oidcSecret)
	withKipitid := withOIDC(kid.Provider, false)
	w := connectTo(t, kid, newTestAppWith(t, func(c *config.Config) { withKipitid(c); c.PublicIP = "127.0.0.1" }))
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	anaID, boID := me(t, ana).ID, me(t, bo).ID
	var d domain.Direct
	again := func() {
		t.Helper()
		if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
			t.Fatal(err)
		}
		w.pull()
		want(t, "open", ana.do("PUT", "/api/directs/"+boID, nil, &d), http.StatusOK)
	}
	again()
	a := call(t, ana, d.ChannelID)
	a.until(t, ws.VoiceState)
	b := call(t, bo, d.ChannelID)
	a.Talk(true)
	b.heard(t, anaID, 20)
	block(t, ana, boID)
	if x, y := a.endedWith(t), b.endedWith(t); x != "not_found" || y != "not_found" {
		t.Errorf("ended with %s and %s", x, y)
	}
	for _, c := range []*client{ana, bo} {
		if code := call(t, c, d.ChannelID).endedWith(t); code != "not_friends" {
			t.Errorf("calling: %s", code)
		}
	}
	want(t, "unblock", ana.do("DELETE", "/api/social/blocks/"+boID, nil, nil), http.StatusNoContent)
	again()
	ringing := call(t, bo, d.ChannelID)
	ringing.until(t, ws.VoiceState)
	block(t, ana, boID)
	if code := ringing.endedWith(t); code != "not_found" {
		t.Errorf("ringing: %s", code)
	}

	var club community
	want(t, "create", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &club), http.StatusCreated)
	joins(t, bo, newInvite(t, ana, club.ID, map[string]int{}).Code)
	room := voiceChannel(t, ana, club.ID)
	a = call(t, ana, room)
	a.until(t, ws.VoiceState)
	b = call(t, bo, room)
	a.Talk(true)
	b.heard(t, anaID, 20)
}

// A block goes to kipitid and comes from it, live both ways; an account not linked to it keeps its own here.
func TestJourneyBlocksAtKipitid(t *testing.T) {
	t.Parallel()
	w := connected(t)
	cy := w.app.join(t, w.app.setUp(t), "cy@kipitchat.test", "Cy")
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	w.pull()
	anaID, boID, cyID := me(t, ana).ID, me(t, bo).ID, me(t, cy).ID
	blocked := func(c *client) string {
		t.Helper()
		var ps []social.Person
		want(t, "blocks", c.do("GET", "/api/social/blocks", nil, &ps), http.StatusOK)
		return names(ps)
	}
	block(t, ana, boID)
	if bs := w.k.Blocks(); len(bs) != 1 || bs[0].Blocker != "sub-ana" || bs[0].Blocked != "sub-bo" || blocked(ana) != "Bo " || blocked(bo) != "" {
		t.Errorf("kipitid's = %+v, ana's = %s", bs, blocked(ana))
	}
	want(t, "yourself", ana.do("PUT", "/api/social/blocks/"+anaID, nil, nil), http.StatusBadRequest, "self_block")
	want(t, "no one", ana.do("PUT", "/api/social/blocks/nobody", nil, nil), http.StatusNotFound, "not_found")
	want(t, "unblock", ana.do("DELETE", "/api/social/blocks/"+boID, nil, nil), http.StatusNoContent)
	want(t, "unblock twice", ana.do("DELETE", "/api/social/blocks/"+boID, nil, nil), http.StatusNotFound)
	if len(w.k.Blocks()) != 0 {
		t.Error("still blocked at kipitid")
	}

	// From another app, while both are connected.
	if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.pull()
	anas, bos := ana.socket(), bo.socket()
	if err := w.k.Block("sub-bo", "sub-ana"); err != nil {
		t.Fatal(err)
	}
	w.pull()
	anas.expect(ws.Friends, nil)
	bos.expect(ws.Friends, nil)
	if blocked(bo) != "Ana " || len(connections(t, ana).Friends) != 0 {
		t.Errorf("bo's = %s", blocked(bo))
	}

	// Cy isn't linked: kept here, and kipitid isn't told.
	block(t, cy, anaID)
	block(t, ana, cyID)
	if blocked(cy) != "Ana " || blocked(ana) != "Cy " || len(w.k.Blocks()) != 1 {
		t.Errorf("cy's = %s, ana's = %s, kipitid's = %+v", blocked(cy), blocked(ana), w.k.Blocks())
	}
	w.pull()
	want(t, "cy unblocks", cy.do("DELETE", "/api/social/blocks/"+anaID, nil, nil), http.StatusNoContent)
	if blocked(cy) != "" || blocked(ana) != "Cy " {
		t.Errorf("cy's = %s, ana's = %s", blocked(cy), blocked(ana))
	}

	// kipitid refusing it: no block here, and the person is told it failed.
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana", Banned: true})
	want(t, "refused", ana.do("PUT", "/api/social/blocks/"+boID, nil, nil), http.StatusServiceUnavailable, "kipitid_unavailable")
	if blocked(ana) != "Cy " {
		t.Errorf("refused, ana's = %s", blocked(ana))
	}
}

// Without kipitid there are blocks still, told to the blocker's tabs alone, and no friends.
func TestJourneyBlocksWithoutKipitid(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	tab, theirs := p.member.socket(), p.owner.socket()
	block(t, p.member, p.ownerID)
	tab.expect(ws.Friends, nil)
	say(t, p.owner, gen, "hello @Member", "")
	theirs.expect(ws.MessageNew, nil) // nothing of the block came first
	tab.expect(ws.MessageNew, nil)
	say(t, p.owner, gen, "@everyone", "")
	tab.expect(ws.MessageNew, nil)
	say(t, p.admin, gen, "@Member", "")
	tab.expect(ws.MessageNew, nil)
	tab.expect(ws.Mention, nil)
	if u, _ := unreadIn(t, p.member, gen); u.Mentions != 1 {
		t.Errorf("the member's = %+v", u)
	}
	var pr social.Profile
	want(t, "profile", p.member.do("GET", "/api/social/people/"+p.ownerID, nil, &pr), http.StatusOK)
	if pr.Relation != social.RelationBlocked {
		t.Errorf("profile = %+v", pr)
	}
	want(t, "a friend", p.member.do("PUT", "/api/social/friends/"+p.adminID, nil, nil), http.StatusNotFound, "not_found")
	want(t, "no picture", p.member.do("GET", "/api/social/people/"+p.ownerID+"/picture?v=1", nil, nil), http.StatusNotFound, "not_found")
}

// A person's picture and avatar id, kipitid's, show wherever they do, and kipitchat serves the picture; removed, it is
// gone and the avatar id stays.
func TestJourneyPictures(t *testing.T) {
	t.Parallel()
	w := connected(t)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana", Picture: "v1"})
	w.pull()
	anaID := me(t, ana).ID
	var club community
	want(t, "create", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &club), http.StatusCreated)
	joins(t, bo, newInvite(t, ana, club.ID, map[string]int{}).Code)
	gen := general(t, ana, club.ID)
	m := say(t, ana, gen, "hi", "")
	say(t, bo, gen, "yes", m.ID)
	shown := func() (out []string) {
		for _, path := range []string{"/api/social/people/" + anaID, "/api/social/connections", "/api/directs", "/api/channels/" + gen + "/messages",
			"/api/communities/" + club.ID + "/members"} {
			if strings.Contains(bo.do("GET", path, nil, nil).String(), `picture":"v1"`) {
				out = append(out, path)
			}
		}
		return out
	}
	if got := shown(); len(got) != 5 {
		t.Errorf("shown at %v", got)
	}
	avatarID := regexp.MustCompile(`"(author_)?avatar(_id|Id)":"sub-ana"`)
	for path, n := range map[string]int{"/api/social/people/" + anaID: 1, "/api/social/connections": 1, "/api/directs": 1,
		"/api/channels/" + gen + "/messages": 2, "/api/communities/" + club.ID + "/members": 1} { // 2: her message, and the reply to it
		if r := bo.do("GET", path, nil, nil).String(); len(avatarID.FindAllString(r, -1)) != n {
			t.Errorf("%s: want her avatar id %d times: %s", path, n, r)
		}
	}
	var self struct{ Picture, AvatarID string }
	want(t, "me", ana.do("GET", "/api/me", nil, &self), http.StatusOK)
	picture := func(v string) response { return bo.do("GET", "/api/social/people/"+anaID+"/picture?v="+v, nil, nil) }
	if r := picture("v1"); self.Picture != "v1" || self.AvatarID != "sub-ana" || r.status != http.StatusOK || !slices.Equal(r.body, clienttest.Picture("v1")) || r.header.Get("Content-Type") != "image/jpeg" {
		t.Errorf("her own %+v, served %d %s", self, r.status, r)
	}
	want(t, "another version", picture("v0"), http.StatusNotFound, "not_found")
	want(t, "signed out", w.app.client(t).do("GET", "/api/social/people/"+anaID+"/picture?v=v1", nil, nil), http.StatusUnauthorized)

	block(t, ana, me(t, bo).ID) // hides neither name nor picture
	want(t, "blocked", picture("v1"), http.StatusOK)
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana"})
	w.pull()
	if got := shown(); len(got) != 0 {
		t.Errorf("removed, still at %v", got)
	}
	want(t, "removed", picture("v1"), http.StatusNotFound, "not_found")
}
