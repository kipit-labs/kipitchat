// Package apps asks kipitogether, server to server, as a person: with a pass kipitid signs for them and that app
// (client.Pass), on its /api/world/v1 routes.
package apps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const (
	name = "kipitogether"
	// askFor is how long it has to answer, and tellFor how long an app has to say which it is: one down doesn't take the
	// others with it.
	askFor  = 3 * time.Second
	tellFor = time.Second
	// appsFor is how long the apps an admin let this one call are kept.
	appsFor = time.Minute
	// maxBody is an answer's most.
	maxBody = 1 << 20
)

// errNone is nothing to show: no kipitogether here, or none the person may use.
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
	app    *client.CallableApp // kipitogether, nil for none
	readAt time.Time
}

var _ domain.TripsApp = (*Apps)(nil)

func New(c *client.Client, people People, log *slog.Logger) *Apps {
	// Never redirected: a pass is for the address kipitid gave.
	h := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Apps{client: c, people: people, log: log, http: h}
}

func (a *Apps) Trips(ctx context.Context, as domain.Asker) (*domain.Trips, error) {
	out := domain.Trips{Trips: []domain.TripName{}}
	at, err := a.ask(ctx, as, "/trips", &out.Trips)
	if errors.Is(err, errNone) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out.URL = at
	return &out, nil
}

// hikeName is a hike as kipitogether writes it.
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
		Next  *domain.TripNext `json:"next"`
		Hikes []hikeName       `json:"hikes"`
	}
	if _, err := a.ask(ctx, as, "/trips/"+url.PathEscape(id), &t); err != nil {
		return domain.Trip{}, found(err)
	}
	out := domain.Trip{TripName: t.TripName, Members: []domain.TripMember{}, Next: t.Next, Hikes: []domain.HikeName{}}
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
	if _, err := a.ask(ctx, as, "/trips/"+url.PathEscape(trip)+"/hikes/"+url.PathEscape(id), &h); err != nil {
		return domain.Hike{}, found(err)
	}
	return domain.Hike{HikeName: h.here(), Trip: h.Trip, Outline: h.Outline}, nil
}

// found is err for one trip: none to ask about is none at all.
func found(err error) error {
	if errors.Is(err, errNone) {
		return domain.ErrNotFound
	}
	return err
}

// ask reads what kipitogether answers someone at path, and says its address.
func (a *Apps) ask(ctx context.Context, as domain.Asker, path string, out any) (string, error) {
	at, err := a.askIt(ctx, as, path, out)
	if errors.Is(err, domain.ErrTripsAway) {
		a.log.Warn("kipitogether isn't answering", "err", err)
	}
	return at, err
}

func (a *Apps) askIt(ctx context.Context, as domain.Asker, path string, out any) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, askFor)
	defer cancel()
	app, err := a.find(ctx)
	if err != nil {
		return "", err
	}
	token, err := a.pass(ctx, app, as)
	if err != nil {
		return "", err
	}
	status, err := a.get(ctx, app.URL+"/api/world/v1"+path, token, out)
	switch {
	case err != nil:
		return "", away("no answer", err)
	case status >= 500:
		return "", fmt.Errorf("%w: status %d", domain.ErrTripsAway, status)
	case status == http.StatusOK:
		return app.URL, nil
	case status != http.StatusNotFound && status != http.StatusUnauthorized: // not in it, or never there yet
		a.log.Warn("kipitogether refused a pass", "status", status)
	}
	return "", errNone
}

func (a *Apps) pass(ctx context.Context, app client.CallableApp, as domain.Asker) (string, error) {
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
	p, err := a.client.Pass(ctx, client.PassRequest{Subject: subject, SID: as.SID, App: app.ID})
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

// find is kipitogether among the apps kipitid lets this one call: each says which it is, as its client id is the
// operator's choice.
func (a *Apps) find(ctx context.Context) (client.CallableApp, error) {
	a.mu.Lock()
	app, fresh := a.app, time.Since(a.readAt) < appsFor
	a.mu.Unlock()
	if !fresh {
		var err error
		if app, err = a.look(ctx, app); err != nil {
			return client.CallableApp{}, err
		}
		a.mu.Lock()
		a.app, a.readAt = app, time.Now()
		a.mu.Unlock()
	}
	if app == nil {
		return client.CallableApp{}, errNone
	}
	return *app, nil
}

// look asks kipitid which apps there are, and those which they are; was is kipitogether as last seen, which needn't say
// it again. nil for none.
func (a *Apps) look(ctx context.Context, was *client.CallableApp) (*client.CallableApp, error) {
	apps, err := a.client.CallableApps(ctx)
	if refused := (*client.APIError)(nil); errors.As(err, &refused) && refused.Status == http.StatusNotFound {
		return nil, nil // a kipitid older than passes
	}
	if err != nil {
		if was == nil {
			a.log.Info("kipitid didn't say which apps there are", "err", err)
			return nil, errNone // never seen here: nothing is missing
		}
		return nil, away("kipitid didn't say which apps there are", err)
	}
	is := make([]bool, len(apps))
	var wg sync.WaitGroup
	for i, app := range apps {
		if was != nil && app.URL == was.URL {
			return &app, nil
		}
		wg.Go(func() {
			var said struct{ App string }
			ctx, cancel := context.WithTimeout(ctx, tellFor)
			defer cancel()
			status, err := a.get(ctx, app.URL+"/api/world/v1/app", "", &said)
			if err != nil || status != http.StatusOK {
				a.log.Info("an app didn't say which it is", "app", app.Name, "status", status, "err", err)
			}
			is[i] = said.App == name
		})
	}
	wg.Wait()
	for i, app := range apps {
		if is[i] {
			return &app, nil
		}
	}
	return nil, nil
}

// get reads what is at a URL into out, when it is there, and says its status.
func (a *Apps) get(ctx context.Context, at, token string, out any) (int, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, at, nil)
	if err != nil {
		return 0, err
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := a.http.Do(r)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return res.StatusCode, nil
	}
	return res.StatusCode, json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(out)
}

func away(what string, err error) error {
	return fmt.Errorf("%w: %s: %w", domain.ErrTripsAway, what, err)
}
