package main

import (
	"net/http"
	"testing"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
)

func connections(t *testing.T, c *client) social.Connections {
	t.Helper()
	var out social.Connections
	want(t, "connections", c.do("GET", "/api/social/connections", nil, &out), http.StatusOK)
	return out
}

func names(ps []social.Person) (out string) {
	for _, p := range ps {
		out += p.Name + " "
	}
	return out
}

// Friends are kipitid's: made here they go there, made in another app they come with the sync; both are told at once.
func TestJourneyFriends(t *testing.T) {
	t.Parallel()
	w := connected(t)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	w.pull()
	anaID, boID := me(t, ana).ID, me(t, bo).ID
	anas, bos := ana.socket(), bo.socket()
	told := func() {
		t.Helper()
		for _, s := range []*socket{anas, bos} {
			s.expect(ws.Friends, nil)
		}
	}

	var rel social.RelationReply
	want(t, "ask", ana.do("PUT", "/api/social/friends/"+boID, nil, &rel), http.StatusOK)
	if rel.Relation != social.RelationOutgoing {
		t.Errorf("asked = %+v", rel)
	}
	told()
	if c := connections(t, bo); names(c.Incoming) != "Ana " || len(c.Friends) != 0 {
		t.Errorf("bo's = %+v", c)
	}
	want(t, "accept", bo.do("PUT", "/api/social/friends/"+anaID, nil, &rel), http.StatusOK)
	told()
	if c := connections(t, ana); names(c.Friends) != "Bo " || len(c.Outgoing) != 0 {
		t.Errorf("ana's = %+v", c)
	}
	if fs := w.k.Friendships(); len(fs) != 1 || !fs[0].Accepted {
		t.Errorf("kipitid's = %+v", fs)
	}
	var p social.Profile
	want(t, "profile", ana.do("GET", "/api/social/people/"+boID, nil, &p), http.StatusOK)
	if p.User.Name != "Bo" || p.Relation != social.RelationFriends {
		t.Errorf("bo's profile = %+v", p)
	}
	want(t, "yourself", ana.do("PUT", "/api/social/friends/"+anaID, nil, nil), http.StatusBadRequest, "self_friend")
	want(t, "no one", ana.do("PUT", "/api/social/friends/nobody", nil, nil), http.StatusNotFound, "not_found")

	// Leaving kipitchat and coming back keeps them.
	want(t, "bo leaves", bo.do("DELETE", "/api/me", map[string]string{"password": ""}, nil), http.StatusNoContent)
	anas.expect(ws.MemberRemove, nil)
	if c := connections(t, ana); names(c.Friends) != "Bo " {
		t.Errorf("ana's, bo gone = %+v", c)
	}
	bo = w.signInFrom(&clienttest.User{Subject: "sub-bo"})
	want(t, "unfriend", bo.do("DELETE", "/api/social/friends/"+anaID, nil, nil), http.StatusNoContent)
	anas.expect(ws.Friends, nil)
	if c := connections(t, ana); len(c.Friends) != 0 {
		t.Errorf("ana's, unfriended = %+v", c)
	}

	// In another app.
	if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.pull()
	anas.expect(ws.Friends, nil)
	if c := connections(t, bo); names(c.Friends) != "Ana " {
		t.Errorf("bo's, from another app = %+v", c)
	}
}

// kipitid refusing a friend action (here a ban kipitchat hasn't pulled yet) says to try again; what kipitchat has still
// shows.
func TestJourneyFriendsRefused(t *testing.T) {
	t.Parallel()
	w := connected(t)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	w.pull()
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana", Banned: true})
	want(t, "ask", ana.do("PUT", "/api/social/friends/"+me(t, bo).ID, nil, nil), http.StatusServiceUnavailable, "kipitid_unavailable")
	connections(t, ana)
}

// An account with a password here, never linked to kipitid, has no friends: asking it, or it asking, says why.
func TestJourneyFriendsNotLinked(t *testing.T) {
	t.Parallel()
	w := connected(t)
	cy := w.app.join(t, w.app.setUp(t), "cy@kipitchat.test", "Cy")
	ana := w.signIn("sub-ana", "Ana")
	want(t, "ask cy", ana.do("PUT", "/api/social/friends/"+me(t, cy).ID, nil, nil), http.StatusConflict, "friend_not_linked")
	want(t, "cy asks", cy.do("PUT", "/api/social/friends/"+me(t, ana).ID, nil, nil), http.StatusConflict, "friend_not_linked")
}

// Without kipitid there are no friends.
func TestJourneyFriendsWithoutKipitid(t *testing.T) {
	t.Parallel()
	adm := newTestApp(t).setUp(t)
	want(t, "connections", adm.do("GET", "/api/social/connections", nil, nil), http.StatusNotFound, "not_found")
	var st struct{ Friends bool }
	want(t, "state", adm.do("GET", "/api/auth/state", nil, &st), http.StatusOK)
	if st.Friends {
		t.Error("friends on")
	}
}
