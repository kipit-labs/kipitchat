package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The communities' routes answer JSON with their status, read only JSON bodies, and say not found for a community
// the caller isn't in.
func TestCommunityRoutes(t *testing.T) {
	a := newAPI(t)
	ana, bo := member(t, a, "ana@b.c", "Ana"), member(t, a, "bo@b.c", "Bo")
	expect := func(what string, w *httptest.ResponseRecorder, status int, c string) {
		t.Helper()
		if w.Code != status || c != "" && code(t, w) != c {
			t.Fatalf("%s: %d %s, want %d %s", what, w.Code, w.Body, status, c)
		}
	}

	w := do(a, "GET", "/api/communities", "", ana, "")
	expect("none yet", w, http.StatusOK, "")
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Errorf("empty list = %s", w.Body)
	}
	r := httptest.NewRequest("POST", "/api/communities", strings.NewReader(`{"name":"Club"}`))
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: ana})
	w = httptest.NewRecorder()
	a.ServeHTTP(w, r)
	expect("a form, not JSON", w, http.StatusBadRequest, "invalid_body")
	expect("unknown field", do(a, "POST", "/api/communities", `{"name":"Club","icon":"x"}`, ana, ""), http.StatusBadRequest, "invalid_body")
	expect("not JSON", do(a, "POST", "/api/communities", `{`, ana, ""), http.StatusBadRequest, "invalid_body")

	w = do(a, "POST", "/api/communities", `{"name":"Club"}`, ana, "")
	expect("create", w, http.StatusCreated, "")
	var c struct{ ID, Name, Role string }
	_ = json.Unmarshal(w.Body.Bytes(), &c)
	w = do(a, "GET", "/api/communities/"+c.ID, "", ana, "")
	expect("read", w, http.StatusOK, "")
	for _, field := range []string{`"name":"Club"`, `"role":"owner"`, `"channels":[{`, `"kind":"text"`, `"name":"general"`, `"position":0`} {
		if !strings.Contains(w.Body.String(), field) {
			t.Errorf("community lacks %s: %s", field, w.Body)
		}
	}
	expect("another's community", do(a, "GET", "/api/communities/"+c.ID, "", bo, ""), http.StatusNotFound, "not_found")
	expect("no community", do(a, "GET", "/api/communities/nope", "", ana, ""), http.StatusNotFound, "not_found")
	expect("cross-site", do(a, "DELETE", "/api/communities/"+c.ID, "", ana, "https://evil.example"), http.StatusForbidden, "cross_origin")

	w = do(a, "POST", "/api/communities/"+c.ID+"/invites", `{"max_uses":2}`, ana, "")
	expect("invite", w, http.StatusCreated, "")
	var i struct{ Code string }
	_ = json.Unmarshal(w.Body.Bytes(), &i)
	w = do(a, "GET", "/api/invites/"+i.Code, "", "", "")
	expect("preview signed out", w, http.StatusOK, "")
	if !strings.Contains(w.Body.String(), `"name":"Club","members":1`) {
		t.Errorf("preview = %s", w.Body)
	}
	if strings.Contains(w.Body.String(), "community_id") {
		t.Errorf("the preview tells someone signed out the community's id: %s", w.Body)
	}
	if w = do(a, "GET", "/api/invites/"+i.Code, "", ana, ""); !strings.Contains(w.Body.String(), `"community_id":"`+c.ID+`"`) {
		t.Errorf("a member's preview = %s", w.Body)
	}
	expect("preview no invite", do(a, "GET", "/api/invites/nope", "", "", ""), http.StatusNotFound, "community_invite_invalid")
	expect("join signed out", do(a, "POST", "/api/invites/"+i.Code, "", "", ""), http.StatusUnauthorized, "signed_out")
	expect("join", do(a, "POST", "/api/invites/"+i.Code, "", bo, ""), http.StatusOK, "")
	expect("member invites", do(a, "POST", "/api/communities/"+c.ID+"/invites", `{}`, bo, ""), http.StatusForbidden, "not_allowed")
	expect("owner leaves", do(a, "DELETE", "/api/communities/"+c.ID+"/members/"+userOf(t, a, ana), "", ana, ""), http.StatusConflict,
		"owner_cannot_leave")
}

// userOf is the id of the account signed in with session.
func userOf(t *testing.T, a *API, session string) string {
	t.Helper()
	var me struct{ ID string }
	_ = json.Unmarshal(do(a, "GET", "/api/me", "", session, "").Body.Bytes(), &me)
	return me.ID
}

// Looking invite codes up is limited per network: past previewFails codes that don't exist, even a real one is refused.
func TestInvitePreviewLimit(t *testing.T) {
	a := newAPI(t)
	ana := member(t, a, "ana@b.c", "Ana")
	var c struct{ ID string }
	_ = json.Unmarshal(do(a, "POST", "/api/communities", `{"name":"Club"}`, ana, "").Body.Bytes(), &c)
	var i struct{ Code string }
	_ = json.Unmarshal(do(a, "POST", "/api/communities/"+c.ID+"/invites", `{}`, ana, "").Body.Bytes(), &i)

	if w := do(a, "GET", "/api/invites/"+i.Code, "", "", ""); w.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", w.Code, w.Body)
	}
	for range previewFails {
		if w := do(a, "GET", "/api/invites/NOSUCHCODE", "", "", ""); w.Code != http.StatusNotFound {
			t.Fatalf("guess: %d %s", w.Code, w.Body)
		}
	}
	if w := do(a, "GET", "/api/invites/"+i.Code, "", "", ""); w.Code != http.StatusTooManyRequests || code(t, w) != "too_many_attempts" {
		t.Fatalf("after the guesses: %d %s", w.Code, w.Body)
	}
	r := httptest.NewRequest("GET", "/api/invites/"+i.Code, nil)
	r.RemoteAddr = "198.51.100.7:1234"
	w := httptest.NewRecorder()
	if a.ServeHTTP(w, r); w.Code != http.StatusOK {
		t.Fatalf("another network: %d %s", w.Code, w.Body)
	}
}
