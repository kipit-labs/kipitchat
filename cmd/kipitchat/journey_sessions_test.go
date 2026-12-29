package main

import (
	"net/http"
	"testing"
	"time"
)

type signedIn struct {
	ID, UserAgent         string
	CreatedAt, LastUsedAt time.Time
	Current               bool
}

// Ana signs in on her phone too, sees both browsers, signs the laptop out from the phone, then everything but the phone.
func TestJourneySessions(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	admin := app.setUp(t)
	laptop := app.join(t, admin, "ana@kipitchat.test", "Ana")
	want(t, "laptop in use", laptop.do("GET", "/api/me", nil, nil), http.StatusOK)
	phone := app.client(t)
	want(t, "sign in", phone.do("POST", "/api/auth/login", map[string]string{"email": "ana@kipitchat.test", "password": password}, nil), http.StatusOK)

	var list []signedIn
	want(t, "sessions", phone.do("GET", "/api/me/sessions", nil, &list), http.StatusOK)
	if len(list) != 2 || !list[0].Current || list[0].UserAgent != "Go-http-client/1.1" || list[0].LastUsedAt.IsZero() || list[1].Current {
		t.Fatalf("sessions = %+v", list)
	}
	want(t, "sign the laptop out", phone.do("DELETE", "/api/me/sessions/"+list[1].ID, nil, nil), http.StatusNoContent)
	want(t, "laptop signed out", laptop.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)
	want(t, "phone still in", phone.do("GET", "/api/me", nil, nil), http.StatusOK)

	want(t, "laptop back", laptop.do("POST", "/api/auth/login", map[string]string{"email": "ana@kipitchat.test", "password": password}, nil), http.StatusOK)
	want(t, "everywhere else", phone.do("DELETE", "/api/me/sessions", nil, nil), http.StatusNoContent)
	want(t, "laptop out again", laptop.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)
	want(t, "admin untouched", admin.do("GET", "/api/me", nil, nil), http.StatusOK)
	want(t, "one left", phone.do("GET", "/api/me/sessions", nil, &list), http.StatusOK)
	if len(list) != 1 || !list[0].Current {
		t.Errorf("sessions = %+v", list)
	}
}
