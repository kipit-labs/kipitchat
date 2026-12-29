package main

import (
	"cmp"
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

type community struct {
	ID, Name, Role, Notify string
	OwnerID                string `json:"owner_id"`
	Channels               []struct{ ID, Kind, Name string }
}

type communityInvite struct {
	Code    string
	Uses    int
	MaxUses int `json:"max_uses"`
}

// people are a community's owner, its admin and member, and people outside it: never in it, banned and kicked.
type people struct {
	app                                            *testApp
	instanceAdmin                                  *client
	id                                             string
	owner, admin, member, outsider, banned, kicked *client
	ownerID, adminID, memberID, bannedID, kickedID string
}

// userID is c's account id.
func userID(t *testing.T, c *client) string {
	t.Helper()
	var me user
	want(t, "me", c.do("GET", "/api/me", nil, &me), http.StatusOK)
	return me.ID
}

// newInvite has c make an invite to the community with limits.
func newInvite(t *testing.T, c *client, id string, limits any) communityInvite {
	t.Helper()
	var i communityInvite
	want(t, "invite", c.do("POST", "/api/communities/"+id+"/invites", limits, &i), http.StatusCreated)
	return i
}

// joins has c join through the invite with code.
func joins(t *testing.T, c *client, code string) {
	t.Helper()
	want(t, "join", c.do("POST", "/api/invites/"+code, nil, nil), http.StatusOK)
}

func newPeople(t *testing.T) *people {
	t.Helper()
	app := newTestApp(t)
	adm := app.setUp(t)
	p := &people{app: app, instanceAdmin: adm, owner: app.join(t, adm, "owner@kipitchat.test", "Owner"), admin: app.join(t, adm, "admin2@kipitchat.test", "Admin"),
		member: app.join(t, adm, "member@kipitchat.test", "Member"), outsider: app.join(t, adm, "out@kipitchat.test", "Out"),
		banned: app.join(t, adm, "banned@kipitchat.test", "Banned"), kicked: app.join(t, adm, "kicked@kipitchat.test", "Kicked")}
	p.ownerID, p.adminID, p.memberID = userID(t, p.owner), userID(t, p.admin), userID(t, p.member)
	p.bannedID, p.kickedID = userID(t, p.banned), userID(t, p.kicked)

	var c community
	want(t, "create", p.owner.do("POST", "/api/communities", map[string]string{"name": " Club "}, &c), http.StatusCreated)
	if c.Name != "Club" || c.Role != "owner" || c.OwnerID != p.ownerID {
		t.Fatalf("created %+v", c)
	}
	p.id = c.ID
	i := newInvite(t, p.owner, p.id, map[string]int{})
	for _, m := range []*client{p.admin, p.member, p.banned, p.kicked} {
		joins(t, m, i.Code)
	}
	want(t, "make admin", p.owner.do("PATCH", "/api/communities/"+p.id+"/members/"+p.adminID, map[string]string{"role": "admin"}, nil),
		http.StatusNoContent)
	want(t, "ban", p.owner.do("PUT", "/api/communities/"+p.id+"/bans/"+p.bannedID, map[string]string{"reason": "spam"}, nil), http.StatusNoContent)
	want(t, "kick", p.admin.do("DELETE", "/api/communities/"+p.id+"/members/"+p.kickedID, nil, nil), http.StatusNoContent)
	return p
}

// Every community route, for everyone: outsiders (never in it, banned, kicked) are told it doesn't exist, members see
// it, admins manage it, the owner alone deletes it.
func TestJourneyCommunityAccess(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	base := "/api/communities/" + p.id
	var c community
	p.owner.do("GET", base, nil, &c)
	general := c.Channels[0].ID
	// dummy is a member the admin and owner act on: put back in before each of their calls.
	dummy := p.app.join(t, p.instanceAdmin, "dummy@kipitchat.test", "Dummy")
	dummyID := userID(t, dummy)
	invite := newInvite(t, p.owner, p.id, map[string]int{})
	reset := func() {
		p.owner.do("DELETE", base+"/bans/"+dummyID, nil, nil)
		joins(t, dummy, invite.Code)
	}

	const no, notFound, forbidden = 0, http.StatusNotFound, http.StatusForbidden
	type row struct {
		method, path string
		body         any
		// For the member, the admin and the owner; outsiders get notFound (or outsiders when set).
		member, admin, owner int
		outsiders            int
		banned               int    // for the banned, when it isn't outsiders
		before               func() // before an allowed call
		path2                func() string
	}
	scratch := func() string { // a channel to delete
		var ch struct{ ID string }
		want(t, "scratch channel", p.owner.do("POST", "/api/channels", map[string]string{"community_id": p.id, "kind": "text", "name": "tmp"}, &ch),
			http.StatusCreated)
		return "/api/channels/" + ch.ID
	}
	revocable := func() string { return base + "/invites/" + newInvite(t, p.owner, p.id, map[string]int{}).Code }
	order := func() any {
		var c community
		p.owner.do("GET", base, nil, &c)
		ids := []string{}
		for _, ch := range c.Channels {
			ids = append(ids, ch.ID)
		}
		return map[string][]string{"ids": ids}
	}
	rows := []row{
		{method: "GET", path: "/api/communities", member: 200, admin: 200, owner: 200, outsiders: 200},
		{method: "POST", path: "/api/communities", body: map[string]string{"name": "Mine"}, member: 201, admin: 201, owner: 201, outsiders: 201},
		{method: "GET", path: base, member: 200, admin: 200, owner: 200},
		{method: "PATCH", path: base, body: map[string]string{"name": "Club"}, member: forbidden, admin: 200, owner: 200},
		{method: "DELETE", path: base, member: forbidden, admin: forbidden, owner: no},
		{method: "GET", path: base + "/members", member: 200, admin: 200, owner: 200},
		{method: "PATCH", path: base + "/members/" + dummyID, body: map[string]string{"role": "member"}, member: forbidden, admin: 204, owner: 204, before: reset},
		{method: "DELETE", path: base + "/members/" + dummyID, member: forbidden, admin: 204, owner: 204, before: reset},
		{method: "GET", path: base + "/bans", member: forbidden, admin: 200, owner: 200},
		{method: "PUT", path: base + "/bans/" + dummyID, body: map[string]string{}, member: forbidden, admin: 204, owner: 204, before: reset},
		{method: "DELETE", path: base + "/bans/" + dummyID, member: forbidden, admin: 204, owner: 204,
			before: func() { reset(); p.owner.do("PUT", base+"/bans/"+dummyID, map[string]string{}, nil) }},
		{method: "GET", path: base + "/invites", member: forbidden, admin: 200, owner: 200},
		{method: "POST", path: base + "/invites", body: map[string]int{"max_uses": 5}, member: forbidden, admin: 201, owner: 201},
		{method: "DELETE", member: forbidden, admin: 204, owner: 204, path2: revocable},
		{method: "GET", path: "/api/invites/" + invite.Code, member: 200, admin: 200, owner: 200, outsiders: 200},
		{method: "PUT", path: base + "/channels/order", member: forbidden, admin: 200, owner: 200},
		{method: "POST", path: "/api/channels", body: map[string]string{"community_id": p.id, "kind": "voice", "name": "Lounge"}, member: forbidden,
			admin: 201, owner: 201},
		{method: "PATCH", path: "/api/channels/" + general, body: map[string]string{"name": "general"}, member: forbidden, admin: 200, owner: 200},
		{method: "DELETE", member: forbidden, admin: 204, owner: 204, path2: scratch},
		// Last: outsiders join.
		{method: "POST", path: "/api/invites/" + invite.Code, member: 200, admin: 200, owner: 200, outsiders: 200, banned: forbidden},
	}
	for _, r := range rows {
		path := r.path
		if r.path2 != nil {
			path = r.path2()
		}
		t.Run(r.method+" "+path, func(t *testing.T) {
			callers := []struct {
				name string
				c    *client
				want int
			}{{"outsider", p.outsider, r.outsiders}, {"banned", p.banned, cmp.Or(r.banned, r.outsiders)}, {"kicked", p.kicked, r.outsiders},
				{"member", p.member, r.member}, {"admin", p.admin, r.admin}, {"owner", p.owner, r.owner}}
			for _, who := range callers {
				status := who.want
				if status == no {
					if who.c == p.outsider || who.c == p.banned || who.c == p.kicked {
						status = notFound
					} else {
						continue
					}
				}
				body := r.body
				if r.path == base+"/channels/order" {
					body = order()
				}
				if status < 300 && r.before != nil {
					r.before()
				}
				if status < 300 && r.path2 != nil {
					path = r.path2()
				}
				res := who.c.do(r.method, path, body, nil)
				switch {
				case res.status != status:
					t.Errorf("%s: %d %s, want %d", who.name, res.status, res, status)
				case who.c == p.banned && r.banned != no && res.code() != "banned_from_community":
					t.Errorf("%s: code %s", who.name, res.code())
				case status == notFound && res.code() != "not_found", status == forbidden && who.c != p.banned && res.code() != "not_allowed":
					t.Errorf("%s: code %s", who.name, res.code())
				}
			}
		})
	}
	want(t, "signed out preview", p.app.client(t).do("GET", "/api/invites/"+invite.Code, nil, nil), http.StatusOK)
	want(t, "signed out list", p.app.client(t).do("GET", "/api/communities", nil, nil), http.StatusUnauthorized, "signed_out")
	want(t, "owner deletes", p.owner.do("DELETE", base, nil, nil), http.StatusNoContent)
	want(t, "member after the delete", p.member.do("GET", base, nil, nil), http.StatusNotFound, "not_found")
}

// An admin of one community reaches nothing of another through their own community's routes: its members, bans,
// invites and channels are not found there.
func TestJourneyCommunityIDOR(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	base := "/api/communities/" + p.id
	var b community
	want(t, "other community", p.outsider.do("POST", "/api/communities", map[string]string{"name": "Other"}, &b), http.StatusCreated)
	p.outsider.do("GET", "/api/communities/"+b.ID, nil, &b)
	bInvite := newInvite(t, p.outsider, b.ID, map[string]int{})
	bMember := p.app.join(t, p.instanceAdmin, "bmember@kipitchat.test", "B member")
	bBanned := p.app.join(t, p.instanceAdmin, "bbanned@kipitchat.test", "B banned")
	bMemberID, bBannedID := userID(t, bMember), userID(t, bBanned)
	joins(t, bMember, bInvite.Code)
	joins(t, bBanned, bInvite.Code)
	want(t, "ban in B", p.outsider.do("PUT", "/api/communities/"+b.ID+"/bans/"+bBannedID, map[string]string{}, nil), http.StatusNoContent)
	var a community
	p.admin.do("GET", base, nil, &a)
	aOrder := []string{}
	for _, ch := range a.Channels {
		aOrder = append(aOrder, ch.ID)
	}
	bChannel := b.Channels[0].ID

	for _, r := range []struct {
		method, path string
		body         any
	}{
		{"PATCH", base + "/members/" + bMemberID, map[string]string{"role": "admin"}},
		{"DELETE", base + "/members/" + bMemberID, nil},
		{"PUT", base + "/bans/" + bMemberID, map[string]string{}},
		{"DELETE", base + "/bans/" + bBannedID, nil},
		{"DELETE", base + "/invites/" + bInvite.Code, nil},
		{"PUT", base + "/channels/order", map[string][]string{"ids": append(aOrder, bChannel)}},
		{"PUT", base + "/channels/order", map[string][]string{"ids": {bChannel}}},
		{"PATCH", "/api/channels/" + bChannel, map[string]string{"name": "mine"}},
		{"DELETE", "/api/channels/" + bChannel, nil},
	} {
		want(t, r.method+" "+r.path, p.admin.do(r.method, r.path, r.body, nil), http.StatusNotFound, "not_found")
	}

	var members []struct {
		UserID string `json:"user_id"`
	}
	want(t, "B's members", p.outsider.do("GET", "/api/communities/"+b.ID+"/members", nil, &members), http.StatusOK)
	var bans []struct {
		UserID string `json:"user_id"`
	}
	want(t, "B's bans", p.outsider.do("GET", "/api/communities/"+b.ID+"/bans", nil, &bans), http.StatusOK)
	want(t, "B's channels", p.outsider.do("GET", "/api/communities/"+b.ID, nil, &b), http.StatusOK)
	if len(members) != 2 || len(bans) != 1 || len(b.Channels) != 1 || b.Channels[0].Name != "general" {
		t.Errorf("B changed: %+v, %+v, %+v", members, bans, b)
	}
	want(t, "B's invite", p.member.do("GET", "/api/invites/"+bInvite.Code, nil, nil), http.StatusOK)
}

// The owner can't be kicked, banned nor leave; no one gives a role above their own or acts on someone they don't
// outrank; the owner hands the community on.
func TestJourneyCommunityRoles(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	base := "/api/communities/" + p.id
	role := func(r string) map[string]string { return map[string]string{"role": r} }
	want(t, "admin kicks the owner", p.admin.do("DELETE", base+"/members/"+p.ownerID, nil, nil), http.StatusForbidden, "not_allowed")
	want(t, "admin bans the owner", p.admin.do("PUT", base+"/bans/"+p.ownerID, map[string]string{}, nil), http.StatusForbidden, "not_allowed")
	want(t, "owner bans themself", p.owner.do("PUT", base+"/bans/"+p.ownerID, map[string]string{}, nil), http.StatusBadRequest, "self")
	want(t, "owner leaves", p.owner.do("DELETE", base+"/members/"+p.ownerID, nil, nil), http.StatusConflict, "owner_cannot_leave")
	want(t, "admin demotes the owner", p.admin.do("PATCH", base+"/members/"+p.ownerID, role("member"), nil), http.StatusForbidden, "not_allowed")
	want(t, "admin makes themself owner", p.admin.do("PATCH", base+"/members/"+p.adminID, role("owner"), nil), http.StatusBadRequest, "self")
	want(t, "admin makes a member owner", p.admin.do("PATCH", base+"/members/"+p.memberID, role("owner"), nil), http.StatusForbidden, "not_allowed")
	want(t, "member makes themself admin", p.member.do("PATCH", base+"/members/"+p.memberID, role("admin"), nil), http.StatusForbidden, "not_allowed")
	want(t, "unknown role", p.owner.do("PATCH", base+"/members/"+p.memberID, role("god"), nil), http.StatusBadRequest, "invalid_role")
	want(t, "admin promotes a member", p.admin.do("PATCH", base+"/members/"+p.memberID, role("admin"), nil), http.StatusNoContent)
	want(t, "admin kicks an admin", p.admin.do("DELETE", base+"/members/"+p.memberID, nil, nil), http.StatusForbidden, "not_allowed")
	want(t, "unknown field", p.owner.do("PATCH", base+"/members/"+p.memberID, map[string]string{"rank": "x"}, nil), http.StatusBadRequest, "invalid_body")

	// Handing on: the old owner stays an admin, and may now leave.
	want(t, "hand on", p.owner.do("PATCH", base+"/members/"+p.adminID, role("owner"), nil), http.StatusNoContent)
	var c community
	p.admin.do("GET", base, nil, &c)
	if c.Role != "owner" || c.OwnerID != p.adminID {
		t.Fatalf("after handing on: %+v", c)
	}
	var ms []struct {
		UserID string `json:"user_id"`
		Role   string
	}
	p.member.do("GET", base+"/members", nil, &ms)
	if len(ms) != 3 || ms[0].UserID != p.adminID || ms[0].Role != "owner" || ms[1].UserID != p.ownerID && ms[2].UserID != p.ownerID {
		t.Fatalf("members = %+v", ms)
	}
	want(t, "the old owner deletes", p.owner.do("DELETE", base, nil, nil), http.StatusForbidden, "not_allowed")
	want(t, "the old owner leaves", p.owner.do("DELETE", base+"/members/"+p.ownerID, nil, nil), http.StatusNoContent)
	want(t, "gone", p.owner.do("GET", base, nil, nil), http.StatusNotFound, "not_found")
}

// Invites: expiry, the use limit, revocation, joining twice, the banned and the kicked, a signed-out preview, and an
// invite that stops with its maker's admin role.
func TestJourneyCommunityInvites(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	base := "/api/communities/" + p.id
	anon := p.app.client(t)
	join := func(c *client, code string) response { return c.do("POST", "/api/invites/"+code, nil, nil) }

	once := newInvite(t, p.admin, p.id, map[string]int{"max_uses": 1, "expires_in": 3600})
	var preview struct {
		Name        string
		Members     int
		CommunityID string `json:"community_id"`
	}
	want(t, "preview", anon.do("GET", "/api/invites/"+once.Code, nil, &preview), http.StatusOK)
	if preview.Name != "Club" || preview.Members != 3 || preview.CommunityID != "" {
		t.Fatalf("preview = %+v", preview)
	}
	want(t, "member's preview", p.member.do("GET", "/api/invites/"+once.Code, nil, &preview), http.StatusOK)
	if preview.CommunityID != p.id {
		t.Fatalf("a member's preview = %+v", preview)
	}
	want(t, "join signed out", join(anon, once.Code), http.StatusUnauthorized, "signed_out")
	want(t, "banned joins", join(p.banned, once.Code), http.StatusForbidden, "banned_from_community")
	want(t, "kicked joins again", join(p.kicked, once.Code), http.StatusOK)
	want(t, "used up", join(p.outsider, once.Code), http.StatusNotFound, "community_invite_invalid")
	want(t, "preview used up", anon.do("GET", "/api/invites/"+once.Code, nil, nil), http.StatusNotFound, "community_invite_invalid")

	// Joining twice lands in the community and doesn't use the invite.
	many := newInvite(t, p.owner, p.id, map[string]int{"max_uses": 2})
	var c community
	want(t, "member joins again", p.member.do("POST", "/api/invites/"+many.Code, nil, &c), http.StatusOK)
	if c.ID != p.id || c.Role != "member" {
		t.Fatalf("joined = %+v", c)
	}
	var live []communityInvite
	p.owner.do("GET", base+"/invites", nil, &live)
	// Newest first: the one newPeople made is second.
	if len(live) != 2 || live[0].Code != many.Code || live[0].Uses != 0 || live[0].MaxUses != 2 {
		t.Fatalf("live invites = %+v", live)
	}

	want(t, "limits", p.owner.do("POST", base+"/invites", map[string]int{"max_uses": 1001}, nil), http.StatusBadRequest, "invalid_invite_limits")
	want(t, "revoke", p.owner.do("DELETE", base+"/invites/"+many.Code, nil, nil), http.StatusNoContent)
	want(t, "revoke again", p.owner.do("DELETE", base+"/invites/"+many.Code, nil, nil), http.StatusNotFound, "not_found")
	want(t, "revoked", join(p.outsider, many.Code), http.StatusNotFound, "community_invite_invalid")

	// An expired invite (written past its expiry: no waiting) lets no one in.
	past := time.Now().Add(-time.Minute)
	if err := p.app.st.CreateCommunityInvite(context.Background(), domain.CommunityInvite{Code: "expired-code", CommunityID: p.id,
		CreatedBy: p.ownerID, ExpiresAt: &past}); err != nil {
		t.Fatal(err)
	}
	want(t, "expired", join(p.outsider, "expired-code"), http.StatusNotFound, "community_invite_invalid")

	// The ban lifted, the banned joins; the admin's invite stops when they stop being admin.
	adminInvite := newInvite(t, p.admin, p.id, map[string]int{})
	want(t, "unban", p.admin.do("DELETE", base+"/bans/"+p.bannedID, nil, nil), http.StatusNoContent)
	want(t, "unbanned joins", join(p.banned, adminInvite.Code), http.StatusOK)
	want(t, "demote the admin", p.owner.do("PATCH", base+"/members/"+p.adminID, map[string]string{"role": "member"}, nil), http.StatusNoContent)
	want(t, "a former admin's invite", join(p.outsider, adminInvite.Code), http.StatusNotFound, "community_invite_invalid")
	want(t, "admin again", p.owner.do("PATCH", base+"/members/"+p.adminID, map[string]string{"role": "admin"}, nil), http.StatusNoContent)
	want(t, "their old invite, still", join(p.outsider, adminInvite.Code), http.StatusNotFound, "community_invite_invalid")

	var mine []community
	p.kicked.do("GET", "/api/communities", nil, &mine)
	if len(mine) != 1 || mine[0].ID != p.id || mine[0].Role != "member" {
		t.Fatalf("kicked's communities = %+v", mine)
	}
}

// Channels: a community starts with #general; admins add, rename, reorder and delete them.
func TestJourneyChannels(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	base := "/api/communities/" + p.id
	var c community
	p.member.do("GET", base, nil, &c)
	if len(c.Channels) != 1 || c.Channels[0].Name != "general" || c.Channels[0].Kind != "text" {
		t.Fatalf("channels = %+v", c.Channels)
	}
	general := c.Channels[0].ID
	var voice struct{ ID, Name string }
	want(t, "add voice", p.admin.do("POST", "/api/channels", map[string]string{"community_id": p.id, "kind": "voice", "name": "Lounge"}, &voice),
		http.StatusCreated)
	want(t, "bad kind", p.admin.do("POST", "/api/channels", map[string]string{"community_id": p.id, "kind": "video", "name": "x"}, nil),
		http.StatusBadRequest, "invalid_channel_kind")
	want(t, "bad name", p.admin.do("PATCH", "/api/channels/"+voice.ID, map[string]string{"name": " "}, nil), http.StatusBadRequest, "invalid_channel_name")
	want(t, "in a community you're not in", p.outsider.do("POST", "/api/channels", map[string]string{"community_id": p.id, "kind": "text", "name": "x"}, nil),
		http.StatusNotFound, "not_found")
	want(t, "rename", p.admin.do("PATCH", "/api/channels/"+voice.ID, map[string]string{"name": "Hall"}, &voice), http.StatusOK)
	want(t, "partial order", p.admin.do("PUT", base+"/channels/order", map[string][]string{"ids": {voice.ID}}, nil), http.StatusBadRequest,
		"invalid_channel_order")
	want(t, "order", p.admin.do("PUT", base+"/channels/order", map[string][]string{"ids": {voice.ID, general}}, nil), http.StatusOK)
	p.member.do("GET", base, nil, &c)
	if len(c.Channels) != 2 || c.Channels[0].ID != voice.ID || c.Channels[0].Name != "Hall" || c.Channels[0].Kind != "voice" {
		t.Fatalf("channels = %+v", c.Channels)
	}
	want(t, "delete", p.admin.do("DELETE", "/api/channels/"+voice.ID, nil, nil), http.StatusNoContent)
	want(t, "delete again", p.admin.do("DELETE", "/api/channels/"+voice.ID, nil, nil), http.StatusNotFound, "not_found")
	want(t, "rename the community", p.admin.do("PATCH", base, map[string]string{"name": ""}, nil), http.StatusBadRequest, "invalid_community_name")
}

// An owner deleting their account passes the community to its admin.
func TestJourneyOwnerDeletesAccount(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	want(t, "delete", p.owner.do("DELETE", "/api/me", map[string]string{"password": password}, nil), http.StatusNoContent)
	var c community
	want(t, "the admin's", p.admin.do("GET", "/api/communities/"+p.id, nil, &c), http.StatusOK)
	if c.Role != "owner" || c.OwnerID != p.adminID {
		t.Errorf("community = %+v", c)
	}
}
