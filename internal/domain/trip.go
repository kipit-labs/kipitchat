package domain

import "context"

// The trips people talk about are kipitogether's: asked for as the reader, never kept here, so a link to one says
// nothing to someone who isn't in it.
var (
	// ErrSignInAgain is kipitid not vouching for the person any more: the session they signed in here from is over there,
	// or they didn't sign in with it.
	ErrSignInAgain = Coded(ErrConflict, "kipitid_session_over", "sign in with kipitid again to see your trips here")
	// ErrTripsAway is kipitogether not answering.
	ErrTripsAway = Coded(ErrUnavailable, "trips_unavailable", "kipitogether isn't answering: try again shortly")
)

// Asker is who kipitogether is asked as: a person here, and the kipitid session they signed in from ("" for none).
type Asker struct{ User, SID string }

// Trips are someone's. URL is kipitogether's address: what starts with it is a link to one.
type Trips struct {
	URL   string     `json:"url"`
	Trips []TripName `json:"trips"`
}

// TripName is a trip in a list. Starts and Ends are its first and last day, YYYY-MM-DD, both "" without dates.
type TripName struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Starts string `json:"starts"`
	Ends   string `json:"ends"`
}

// Trip is a trip in a few words. Next is what comes next in its plan, nil for nothing.
type Trip struct {
	TripName
	Members []TripMember `json:"members"`
	Next    *TripNext    `json:"next"`
	Hikes   []HikeName   `json:"hikes"`
}

// TripMember is someone in a trip: ID and Picture are "" for one with no account here.
type TripMember struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Picture  string `json:"picture"`
	AvatarID string `json:"avatar_id"`
}

// TripNext is an event of the plan; Starts is the clock on the wall there, "" for none.
type TripNext struct {
	Title  string `json:"title"`
	Date   string `json:"date"`
	Starts string `json:"starts"`
}

// HikeName is a hike of a trip's plan; Date is "" for an idea, or without dates.
type HikeName struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Date      string  `json:"date"`
	DistanceM float64 `json:"distance_m"`
	GainM     float64 `json:"gain_m"`
}

// Hike is a hike in a few words. Outline is its route, drawn small: each point of its segments as [lon, lat].
type Hike struct {
	HikeName
	Trip    TripName       `json:"trip"`
	Outline [][][2]float64 `json:"outline"`
}

// TripsApp is kipitogether, asked as a person: a trip they aren't in is ErrNotFound.
type TripsApp interface {
	// Trips is nil when there is no kipitogether here, or none they may use.
	Trips(ctx context.Context, as Asker) (*Trips, error)
	Trip(ctx context.Context, as Asker, id string) (Trip, error)
	Hike(ctx context.Context, as Asker, trip, id string) (Hike, error)
}
