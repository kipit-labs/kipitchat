package main

// The trips of kipitrip, asked of it as the reader: a server here answers as its /api/world/v1 does.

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

// fakeKipitrip is kipitrip with one trip, Ana's alone, or answering status.
type fakeKipitrip struct {
	*httptest.Server
	status int
	// name is what it says it is: "kipitogether" up to 0.12.
	name string
	// answered is the body of the last answers to its poll p1.
	answered string
	pass     struct {
		Aud, Sub string
		Write    bool
	}
}

func newKipitrip(t *testing.T) *fakeKipitrip {
	f := &fakeKipitrip{name: "kipitrip"}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/world/v1/app" {
			_, _ = io.WriteString(w, `{"app":"`+f.name+`"}`)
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
			_, _ = io.WriteString(w, `[{`+trip+`,"space":"s1","canEdit":true},{"id":"t2","name":"Seen only","space":"s2","canEdit":false},{"id":"t3","name":"Its own","space":"","canEdit":true}]`)
		case path == "/t1" && mine:
			_, _ = io.WriteString(w, `{`+trip+`,"members":[{"name":"Ana","avatarId":"sub-ana"},{"name":"Zed","avatarId":"sub-zed"}],
				"next":{"title":"Train","date":"2099-06-11","starts":"07:42"},"hikes":[{`+hike+`}],"polls":[{"id":"p1","question":"When?"}]}`)
		case path == "/t1/hikes/e1" && mine:
			_, _ = io.WriteString(w, `{`+hike+`,"trip":{`+trip+`},"outline":[[[5.5,44.8],[5.51,44.81]]]}`)
		case path == "/t1/polls/p1" && mine:
			_, _ = io.WriteString(w, `{"id":"p1","question":"When?","trip":{`+trip+`},"dates":true,"closed":false,"chosen":"","waiting":["Zed"],
				"options":[{"id":"o1","starts":"2099-06-11","ends":"2099-06-13","yes":3,"maybe":1,"no":0,"mine":"maybe"}]}`)
		case path == "/t1/polls/p1/answers" && mine && r.Method == "PUT" && f.pass.Write:
			raw, _ := io.ReadAll(r.Body)
			f.answered = string(raw)
			w.WriteHeader(http.StatusNoContent)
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

// A kipitrip from when it was called kipitogether shows its trips too.
func TestJourneyTripsOfKipitogether(t *testing.T) {
	w, trips := connected(t), newKipitrip(t)
	trips.name = "kipitogether"
	w.k.Allow(kipitid.CallableApp{ID: "my-trips", Name: "Trips", URL: trips.URL})
	w.signIn("sub-ana", "Ana")
	var list *domain.Trips
	want(t, "trips", w.from("sub-ana").do("GET", "/api/trips", nil, &list), http.StatusOK)
	if list == nil || len(list.Trips) != 3 {
		t.Errorf("trips %+v", list)
	}
}

func TestJourneyTrips(t *testing.T) {
	w, trips := connected(t), newKipitrip(t)
	other := httptest.NewServer(http.NotFoundHandler()) // an app that doesn't say which it is
	t.Cleanup(other.Close)
	w.k.Allow(kipitid.CallableApp{ID: "docs", Name: "Docs", URL: other.URL})
	w.k.Allow(kipitid.CallableApp{ID: "my-trips", Name: "Trips", URL: trips.URL})
	w.signIn("sub-ana", "Ana")
	w.signIn("sub-bo", "Bo")
	ana, bo := w.from("sub-ana"), w.from("sub-bo")

	var list *domain.Trips
	want(t, "trips", ana.do("GET", "/api/trips", nil, &list), http.StatusOK)
	if list == nil || list.URL != trips.URL || len(list.Trips) != 3 || list.Trips[0].Album || list.Trips[0].Name != "Vercors" {
		t.Fatalf("trips %+v", list)
	}
	if p := trips.pass; p.Sub != "sub-ana" || p.Aud != "my-trips" || p.Write {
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
	if list == nil || list.URL != trips.URL || len(list.Trips) != 0 {
		t.Errorf("bo's trips %+v", list)
	}
	for _, path := range []string{"/api/trips/t1", "/api/trips/t1/hikes/e1", "/api/trips/..%2Fapp"} {
		want(t, "bo's "+path, bo.do("GET", path, nil, nil), http.StatusNotFound, "not_found")
	}

	trips.status = http.StatusBadGateway
	want(t, "away", ana.do("GET", "/api/trips/t1", nil, nil), http.StatusServiceUnavailable, "trips_unavailable")
	want(t, "away, the list", ana.do("GET", "/api/trips", nil, nil), http.StatusServiceUnavailable, "trips_unavailable")
	trips.status = http.StatusUnauthorized // kipitrip doesn't know them yet
	list = &domain.Trips{}
	want(t, "never there", ana.do("GET", "/api/trips", nil, &list), http.StatusOK)
	if list != nil {
		t.Errorf("never there: %+v", list)
	}
	trips.status = 0
	before := w.signIn("sub-ana", "Ana") // from no kipitid session it named
	want(t, "no session", before.do("GET", "/api/trips", nil, nil), http.StatusConflict, "kipitid_session_over")
}

// Ana answers a poll here; what kipitrip says of it is passed on.
func TestJourneyPolls(t *testing.T) {
	w, trips := connected(t), newKipitrip(t)
	w.k.Allow(kipitid.CallableApp{ID: "my-trips", Name: "Trips", URL: trips.URL, Write: true})
	w.signIn("sub-ana", "Ana")
	w.signIn("sub-bo", "Bo")
	ana, bo := w.from("sub-ana"), w.from("sub-bo")
	const poll = "/api/trips/t1/polls/p1"
	yes := map[string]string{"o1": "yes"}

	var trip domain.Trip
	want(t, "trip", ana.do("GET", "/api/trips/t1", nil, &trip), http.StatusOK)
	if len(trip.Polls) != 1 || trip.Polls[0].Question != "When?" {
		t.Errorf("polls %+v", trip.Polls)
	}
	var p domain.Poll
	want(t, "poll", ana.do("GET", poll, nil, &p), http.StatusOK)
	if p.Question != "When?" || p.Trip.Name != "Vercors" || !p.Dates || !p.CanAnswer || len(p.Waiting) != 1 || len(p.Options) != 1 ||
		p.Options[0] != (domain.PollOption{ID: "o1", Starts: "2099-06-11", Ends: "2099-06-13", Yes: 3, Maybe: 1, Mine: "maybe"}) {
		t.Errorf("poll %+v", p)
	}
	if trips.pass.Write {
		t.Error("read with a pass to write")
	}
	want(t, "answer", ana.do("PUT", poll+"/answers", yes, nil), http.StatusNoContent)
	if trips.answered != `{"o1":"yes"}` || trips.pass.Sub != "sub-ana" {
		t.Errorf("answered %s as %+v", trips.answered, trips.pass)
	}
	want(t, "no answers", ana.do("PUT", poll+"/answers", nil, nil), http.StatusBadRequest)
	want(t, "none", ana.do("PUT", poll+"/answers", map[string]string{}, nil), http.StatusBadRequest)
	want(t, "bo's", bo.do("GET", poll, nil, nil), http.StatusNotFound, "not_found")
	want(t, "bo's answer", bo.do("PUT", poll+"/answers", yes, nil), http.StatusNotFound, "not_found")
	for status, as := range map[int]struct {
		status int
		code   string
	}{
		http.StatusConflict:   {http.StatusConflict, "poll_closed"},
		http.StatusBadRequest: {http.StatusBadRequest, "invalid"},
		http.StatusBadGateway: {http.StatusServiceUnavailable, "trips_unavailable"},
	} {
		trips.status = status
		want(t, as.code, ana.do("PUT", poll+"/answers", yes, nil), as.status, as.code)
	}
}

// An admin lets kipitchat only see the trips: a poll shows, to answer over there.
func TestJourneyPollsToSee(t *testing.T) {
	w, trips := connected(t), newKipitrip(t)
	w.k.Allow(kipitid.CallableApp{ID: "my-trips", Name: "Trips", URL: trips.URL})
	w.signIn("sub-ana", "Ana")
	ana := w.from("sub-ana")
	p := domain.Poll{CanAnswer: true}
	want(t, "poll", ana.do("GET", "/api/trips/t1/polls/p1", nil, &p), http.StatusOK)
	if p.CanAnswer {
		t.Error("says it can be answered here")
	}
	want(t, "answer", ana.do("PUT", "/api/trips/t1/polls/p1/answers", map[string]string{"o1": "yes"}, nil), http.StatusForbidden, "trips_read_only")
	if trips.answered != "" {
		t.Errorf("answered %s", trips.answered)
	}
}

// Nothing to show: an admin let kipitchat call no kipitrip, or there is no kipitid.
func TestJourneyNoTrips(t *testing.T) {
	w := connected(t)
	w.signIn("sub-ana", "Ana")
	alone := newTestApp(t)
	for what, c := range map[string]*client{"no kipitrip": w.from("sub-ana"), "no kipitid": alone.setUp(t)} {
		list := &domain.Trips{}
		want(t, what, c.do("GET", "/api/trips", nil, &list), http.StatusOK)
		if list != nil {
			t.Errorf("%s: %+v", what, list)
		}
		want(t, what, c.do("GET", "/api/trips/t1", nil, nil), http.StatusNotFound, "not_found")
		want(t, what, c.do("GET", "/api/trips/t1/hikes/e1", nil, nil), http.StatusNotFound, "not_found")
		want(t, what, c.do("GET", "/api/trips/t1/polls/p1", nil, nil), http.StatusNotFound, "not_found")
		want(t, what, c.do("PUT", "/api/trips/t1/polls/p1/answers", map[string]string{"o1": "yes"}, nil), http.StatusNotFound, "not_found")
	}
}
