// Package apps asks kipitrip, and kipitdocs for the photos of its trips, server to server, as a person: with a pass
// kipitid signs for them and that app (client.Pass), on its /api/world/v1 routes.
package apps

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const (
	kipitrip, docs = "kipitrip", "kipitdocs"
	// before is what kipitrip says it is up to 0.12.
	before = "kipitogether"
	// askFor is how long it has to answer, and tellFor how long an app has to say which it is: one down doesn't take the
	// others with it.
	askFor  = 3 * time.Second
	tellFor = time.Second
	// appsFor is how long the apps an admin let this one call are kept.
	appsFor = time.Minute
	// maxBody is an answer's most.
	maxBody = 1 << 20
)

// errNone is nothing to show: no kipitrip here, or none the person may use.
var errNone = errors.New("no such app for them")

// People tells kipitid's people from those here; ErrNotFound for one without the other.
type People struct {
	// Subject is the kipitid id of a person here, and User who one is.
	Subject func(ctx context.Context, user string) (string, error)
	User    func(ctx context.Context, subject string) (domain.User, error)
}

type Apps struct {
	client *client.Client
	people People
	log    *slog.Logger
	http   *http.Client

	mu     sync.Mutex
	apps   []client.CallableApp
	readAt time.Time
	names  map[string]string // which app is at a URL, once it said
}

var _ domain.TripsApp = (*Apps)(nil)

func New(c *client.Client, people People, log *slog.Logger) *Apps {
	// Never redirected: a pass is for the address kipitid gave.
	h := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Apps{client: c, people: people, log: log, http: h, names: map[string]string{}}
}

// listed is a trip as kipitrip lists it: Space is its id at kipitid, "" for one only kipitrip knows.
type listed struct {
	domain.TripName
	Space   string `json:"space"`
	CanEdit bool   `json:"canEdit"`
}

// album is whether the trip has one the person may add to.
func (l listed) album() bool { return l.Space != "" && l.CanEdit }

func (a *Apps) Trips(ctx context.Context, as domain.Asker) (*domain.Trips, error) {
	var ts []listed
	app, err := a.ask(ctx, as, "/trips", nil, &ts)
	if errors.Is(err, errNone) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d, err := a.find(ctx, docs)
	photos := err == nil && d.Write // without it there are no albums, which takes nothing from the trips
	out := domain.Trips{URL: app.URL, Trips: []domain.ListedTrip{}}
	for _, t := range ts {
		out.Trips = append(out.Trips, domain.ListedTrip{TripName: t.TripName, Album: photos && t.album()})
	}
	return &out, nil
}

// hikeName is a hike as kipitrip writes it.
type hikeName struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Date           string  `json:"date"`
	DistanceM      float64 `json:"distanceM"`
	ElevationGainM float64 `json:"elevationGainM"`
}

func (h hikeName) here() domain.HikeName {
	return domain.HikeName{ID: h.ID, Name: h.Name, Date: h.Date, DistanceM: h.DistanceM, GainM: h.ElevationGainM}
}

func (a *Apps) Trip(ctx context.Context, as domain.Asker, id string) (domain.Trip, error) {
	var t struct {
		domain.TripName
		Members []struct {
			Name     string `json:"name"`
			AvatarID string `json:"avatarId"`
		} `json:"members"`
		Next  *domain.TripNext  `json:"next"`
		Hikes []hikeName        `json:"hikes"`
		Polls []domain.PollName `json:"polls"`
	}
	if _, err := a.ask(ctx, as, "/trips/"+url.PathEscape(id), nil, &t); err != nil {
		return domain.Trip{}, found(err)
	}
	out := domain.Trip{TripName: t.TripName, Members: []domain.TripMember{}, Next: t.Next, Hikes: []domain.HikeName{}, Polls: t.Polls}
	if out.Polls == nil { // a kipitrip older than them
		out.Polls = []domain.PollName{}
	}
	for _, m := range t.Members {
		member := domain.TripMember{Name: m.Name, AvatarID: m.AvatarID}
		u, err := a.people.User(ctx, m.AvatarID)
		if err != nil && !domain.IsKind(err, domain.ErrNotFound) {
			return domain.Trip{}, err
		}
		if err == nil {
			member.ID, member.Picture = u.ID, u.Picture
		}
		out.Members = append(out.Members, member)
	}
	for _, h := range t.Hikes {
		out.Hikes = append(out.Hikes, h.here())
	}
	return out, nil
}

func (a *Apps) Hike(ctx context.Context, as domain.Asker, trip, id string) (domain.Hike, error) {
	var h struct {
		hikeName
		Trip    domain.TripName `json:"trip"`
		Outline [][][2]float64  `json:"outline"`
	}
	if _, err := a.ask(ctx, as, "/trips/"+url.PathEscape(trip)+"/hikes/"+url.PathEscape(id), nil, &h); err != nil {
		return domain.Hike{}, found(err)
	}
	return domain.Hike{HikeName: h.here(), Trip: h.Trip, Outline: h.Outline}, nil
}

func pollPath(trip, id string) string {
	return "/trips/" + url.PathEscape(trip) + "/polls/" + url.PathEscape(id)
}

func (a *Apps) Poll(ctx context.Context, as domain.Asker, trip, id string) (domain.Poll, error) {
	var p domain.Poll // kipitrip writes one as here
	app, err := a.ask(ctx, as, pollPath(trip, id), nil, &p)
	if err != nil {
		return domain.Poll{}, found(err)
	}
	p.CanAnswer = app.Write
	return p, nil
}

func (a *Apps) AnswerPoll(ctx context.Context, as domain.Asker, trip, id string, answers map[string]string) error {
	_, err := a.ask(ctx, as, pollPath(trip, id)+"/answers", answers, nil)
	return found(err)
}

// found is err for one trip: none to ask about is none at all.
func found(err error) error {
	if errors.Is(err, errNone) {
		return domain.ErrNotFound
	}
	return err
}

// ask reads what kipitrip answers someone at path into out, or puts answers there, and says which app it is.
func (a *Apps) ask(ctx context.Context, as domain.Asker, path string, answers map[string]string, out any) (client.CallableApp, error) {
	app, err := a.askIt(ctx, as, path, answers, out)
	if errors.Is(err, domain.ErrTripsAway) {
		a.log.Warn("kipitrip isn't answering", "err", err)
	}
	return app, err
}

func (a *Apps) askIt(ctx context.Context, as domain.Asker, path string, answers map[string]string, out any) (client.CallableApp, error) {
	ctx, cancel := context.WithTimeout(ctx, askFor)
	defer cancel()
	none, write := client.CallableApp{}, answers != nil
	app, err := a.find(ctx, kipitrip)
	if err != nil {
		return none, err
	}
	if write && !app.Write {
		return none, domain.ErrTripsReadOnly
	}
	token, err := a.pass(ctx, app, as, write)
	if err != nil {
		return none, err
	}
	var status int
	if at := app.URL + "/api/world/v1" + path; write {
		status, err = a.put(ctx, at, token, answers)
	} else {
		status, err = a.get(ctx, at, token, out)
	}
	switch {
	case err != nil:
		return none, away("no answer", err)
	case status >= 500:
		return none, fmt.Errorf("%w: status %d", domain.ErrTripsAway, status)
	case status == http.StatusOK, status == http.StatusNoContent:
		return app, nil
	case write && status == http.StatusConflict:
		return none, domain.ErrPollClosed
	case write && status == http.StatusBadRequest:
		return none, fmt.Errorf("%w: not an answer to this poll", domain.ErrInvalid)
	case status != http.StatusNotFound && status != http.StatusUnauthorized: // not in it, or never there yet
		a.log.Warn("kipitrip refused a pass", "status", status)
	}
	return none, errNone
}

func (a *Apps) pass(ctx context.Context, app client.CallableApp, as domain.Asker, write bool) (string, error) {
	subject, err := a.people.Subject(ctx, as.User)
	if domain.IsKind(err, domain.ErrNotFound) { // an account made here: it has no trips
		return "", errNone
	}
	if err != nil {
		return "", err
	}
	if as.SID == "" {
		return "", domain.ErrSignInAgain
	}
	p, err := a.client.Pass(ctx, client.PassRequest{Subject: subject, SID: as.SID, App: app.ID, Write: write})
	var refused *client.APIError
	switch {
	case err == nil:
		return p.Token, nil
	case errors.As(err, &refused) && refused.Code == "session_over":
		return "", domain.ErrSignInAgain
	case errors.As(err, &refused) && refused.Status < 500: // the admin says no, or the person may not use that app
		return "", errNone
	default:
		return "", away("kipitid gave no pass", err)
	}
}

// find is the app of that name among those kipitid lets this one call: each says which it is, as its client id is the
// operator's choice.
func (a *Apps) find(ctx context.Context, name string) (client.CallableApp, error) {
	apps, err := a.callable(ctx)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		if !slices.Contains(slices.Collect(maps.Values(a.names)), name) {
			a.log.Info("kipitid didn't say which apps there are", "err", err)
			err = errNone // never seen here: nothing is missing
		}
		return client.CallableApp{}, err
	}
	for _, app := range apps {
		if a.names[app.URL] == name {
			return app, nil
		}
	}
	return client.CallableApp{}, errNone
}

// callable are the apps this one may call, those new to it asked which they are.
func (a *Apps) callable(ctx context.Context) ([]client.CallableApp, error) {
	a.mu.Lock()
	apps, fresh := a.apps, time.Since(a.readAt) < appsFor
	a.mu.Unlock()
	if fresh {
		return apps, nil
	}
	apps, err := a.client.CallableApps(ctx)
	if refused := (*client.APIError)(nil); errors.As(err, &refused) && refused.Status == http.StatusNotFound {
		apps, err = nil, nil // a kipitid older than passes
	}
	if err != nil {
		return nil, away("kipitid didn't say which apps there are", err)
	}
	var wg sync.WaitGroup
	for _, app := range apps {
		a.mu.Lock()
		known := a.names[app.URL] != ""
		a.mu.Unlock()
		if known {
			continue
		}
		wg.Go(func() {
			var said struct{ App string }
			ctx, cancel := context.WithTimeout(ctx, tellFor)
			defer cancel()
			status, err := a.get(ctx, app.URL+"/api/world/v1/app", "", &said)
			if err != nil || status != http.StatusOK {
				a.log.Info("an app didn't say which it is", "app", app.Name, "status", status, "err", err)
				return
			}
			a.mu.Lock()
			defer a.mu.Unlock()
			if said.App == before {
				said.App = kipitrip
			}
			a.names[app.URL] = said.App
		})
	}
	wg.Wait()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.apps, a.readAt = apps, time.Now()
	return apps, nil
}

// get reads what is at a URL into out, when it is there, and says its status.
func (a *Apps) get(ctx context.Context, at, token string, out any) (int, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, at, nil)
	if err != nil {
		return 0, err
	}
	return a.send(r, token, out)
}

// put sends in to a URL, and says its status.
func (a *Apps) put(ctx context.Context, at, token string, in any) (int, error) {
	raw, err := json.Marshal(in)
	if err != nil {
		return 0, err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPut, at, bytes.NewReader(raw))
	if err != nil {
		return 0, err
	}
	r.Header.Set("Content-Type", "application/json")
	return a.send(r, token, nil)
}

func (a *Apps) send(r *http.Request, token string, out any) (int, error) {
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := a.http.Do(r)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || out == nil {
		return res.StatusCode, nil
	}
	return res.StatusCode, json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(out)
}

func away(what string, err error) error {
	return fmt.Errorf("%w: %s: %w", domain.ErrTripsAway, what, err)
}
