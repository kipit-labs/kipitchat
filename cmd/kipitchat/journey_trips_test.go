package main

// The trips of kipitogether, asked of it as the reader: a server here answers as its /api/world/v1 does.

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// fakeTogether is kipitogether with one trip, Ana's alone, or answering status.
type fakeTogether struct {
	*httptest.Server
	status int
	pass   struct {
		Aud, Sub string
		Write    bool
	}
}

func newTogether(t *testing.T) *fakeTogether {
	f := &fakeTogether{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/world/v1/app" {
			_, _ = io.WriteString(w, `{"app":"kipitogether"}`)
			return
		}
		_, claims, _ := strings.Cut(r.Header.Get("Authorization"), ".")
		claims, _, _ = strings.Cut(claims, ".")
		raw, _ := base64.RawURLEncoding.DecodeString(claims)
		_ = json.Unmarshal(raw, &f.pass)
		const trip = `"id":"t1","name":"Vercors","starts":"2099-06-11","ends":"2099-06-13"`
		const hike = `"id":"e1","name":"Grand Veymont","date":"2099-06-12","distanceM":14200,"elevationGainM":1050`
		mine := f.pass.Sub == "sub-ana"
		switch path := strings.TrimPrefix(r.URL.Path, "/api/world/v1/trips"); {
		case f.status != 0:
			w.WriteHeader(f.status)
		case path == "" && !mine:
			_, _ = io.WriteString(w, `[]`)
		case path == "":
			_, _ = io.WriteString(w, `[{`+trip+`}]`)
		case path == "/t1" && mine:
			_, _ = io.WriteString(w, `{`+trip+`,"members":[{"name":"Ana","avatarId":"sub-ana"},{"name":"Zed","avatarId":"sub-zed"}],
				"next":{"title":"Train","date":"2099-06-11","starts":"07:42"},"hikes":[{`+hike+`}]}`)
		case path == "/t1/hikes/e1" && mine:
			_, _ = io.WriteString(w, `{`+hike+`,"trip":{`+trip+`},"outline":[[[5.5,44.8],[5.51,44.81]]]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (w *world) from(subject string) *client {
	return w.signInFrom(&clienttest.User{Subject: subject, SID: "sid-" + subject})
}

func TestJourneyTrips(t *testing.T) {
	w, together := connected(t), newTogether(t)
	other := httptest.NewServer(http.NotFoundHandler()) // an app that doesn't say which it is
	t.Cleanup(other.Close)
	w.k.Allow(kipitid.CallableApp{ID: "docs", Name: "Docs", URL: other.URL})
	w.k.Allow(kipitid.CallableApp{ID: "my-trips", Name: "Trips", URL: together.URL})
	w.signIn("sub-ana", "Ana")
	w.signIn("sub-bo", "Bo")
	ana, bo := w.from("sub-ana"), w.from("sub-bo")

	var list *domain.Trips
	want(t, "trips", ana.do("GET", "/api/trips", nil, &list), http.StatusOK)
	if list == nil || list.URL != together.URL || len(list.Trips) != 1 || list.Trips[0].Name != "Vercors" {
		t.Fatalf("trips %+v", list)
	}
	if p := together.pass; p.Sub != "sub-ana" || p.Aud != "my-trips" || p.Write {
		t.Errorf("asked with %+v", p)
	}
	var trip domain.Trip
	want(t, "trip", ana.do("GET", "/api/trips/t1", nil, &trip), http.StatusOK)
	if trip.Name != "Vercors" || trip.Next == nil || trip.Next.Title != "Train" || len(trip.Hikes) != 1 || trip.Hikes[0].DistanceM != 14200 || trip.Hikes[0].GainM != 1050 {
		t.Errorf("trip %+v", trip)
	}
	// Ana has an account here, Zed doesn't.
	if ms := trip.Members; len(ms) != 2 || ms[0].ID != me(t, ana).ID || ms[1] != (domain.TripMember{Name: "Zed", AvatarID: "sub-zed"}) {
		t.Errorf("members %+v", ms)
	}
	var hike domain.Hike
	want(t, "hike", ana.do("GET", "/api/trips/t1/hikes/e1", nil, &hike), http.StatusOK)
	if hike.Name != "Grand Veymont" || hike.Trip.Name != "Vercors" || len(hike.Outline) != 1 || hike.Outline[0][1] != [2]float64{5.51, 44.81} {
		t.Errorf("hike %+v", hike)
	}

	// Bo isn't in it: the link tells them nothing.
	want(t, "bo's trips", bo.do("GET", "/api/trips", nil, &list), http.StatusOK)
	if list == nil || list.URL != together.URL || len(list.Trips) != 0 {
		t.Errorf("bo's trips %+v", list)
	}
	for _, path := range []string{"/api/trips/t1", "/api/trips/t1/hikes/e1", "/api/trips/..%2Fapp"} {
		want(t, "bo's "+path, bo.do("GET", path, nil, nil), http.StatusNotFound, "not_found")
	}

	together.status = http.StatusBadGateway
	want(t, "away", ana.do("GET", "/api/trips/t1", nil, nil), http.StatusServiceUnavailable, "trips_unavailable")
	want(t, "away, the list", ana.do("GET", "/api/trips", nil, nil), http.StatusServiceUnavailable, "trips_unavailable")
	together.status = http.StatusUnauthorized // kipitogether doesn't know them yet
	list = &domain.Trips{}
	want(t, "never there", ana.do("GET", "/api/trips", nil, &list), http.StatusOK)
	if list != nil {
		t.Errorf("never there: %+v", list)
	}
	together.status = 0
	before := w.signIn("sub-ana", "Ana") // from no kipitid session it named
	want(t, "no session", before.do("GET", "/api/trips", nil, nil), http.StatusConflict, "kipitid_session_over")
}

// Nothing to show: an admin let kipitchat call no kipitogether, or there is no kipitid.
func TestJourneyNoTrips(t *testing.T) {
	w := connected(t)
	w.signIn("sub-ana", "Ana")
	alone := newTestApp(t)
	for what, c := range map[string]*client{"no kipitogether": w.from("sub-ana"), "no kipitid": alone.setUp(t)} {
		list := &domain.Trips{}
		want(t, what, c.do("GET", "/api/trips", nil, &list), http.StatusOK)
		if list != nil {
			t.Errorf("%s: %+v", what, list)
		}
		want(t, what, c.do("GET", "/api/trips/t1", nil, nil), http.StatusNotFound, "not_found")
		want(t, what, c.do("GET", "/api/trips/t1/hikes/e1", nil, nil), http.StatusNotFound, "not_found")
	}
}
