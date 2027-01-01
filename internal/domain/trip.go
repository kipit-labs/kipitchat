package domain

import (
	"context"
	"io"
)

// The trips people talk about are kipitogether's: asked for as the reader, never kept here, so a link to one says
// nothing to someone who isn't in it.
var (
	// ErrSignInAgain is kipitid not vouching for the person any more: the session they signed in here from is over there,
	// or they didn't sign in with it.
	ErrSignInAgain = Coded(ErrConflict, "kipitid_session_over", "sign in with kipitid again to see your trips here")
	// ErrTripsAway is kipitogether not answering.
	ErrTripsAway = Coded(ErrUnavailable, "trips_unavailable", "kipitogether isn't answering: try again shortly")
	// ErrPollClosed is an answer to a poll that takes none any more.
	ErrPollClosed = Coded(ErrConflict, "poll_closed", "this poll is closed")
	// ErrTripsReadOnly is an admin letting this app see the trips, and change nothing of them.
	ErrTripsReadOnly = Coded(ErrForbidden, "trips_read_only", "answer in kipitogether: this app may only see the trips")
	// ErrAlbumAway is kipitdocs, which has the trips' photos, not answering.
	ErrAlbumAway = Coded(ErrUnavailable, "album_unavailable", "kipitdocs isn't answering: try again shortly")
	// ErrAlbumPhoto is a photo kipitdocs doesn't take.
	ErrAlbumPhoto = Coded(ErrInvalid, "album_photo_refused", "an album takes JPEG and PNG photos of 50 MB at most")
	// ErrAlbumShut is kipitdocs not letting the person add to the trip: they never opened it, or may not any more.
	ErrAlbumShut = Coded(ErrForbidden, "album_shut", "kipitdocs doesn't take your photos of this trip: open kipitdocs once, then try again")
)

// MaxAlbumPhoto is the most a photo of an album has, kipitdocs's limit.
const MaxAlbumPhoto = 50 << 20

// Asker is who kipitogether is asked as: a person here, and the kipitid session they signed in from ("" for none).
type Asker struct{ User, SID string }

// Trips are someone's. URL is kipitogether's address: what starts with it is a link to one.
type Trips struct {
	URL   string       `json:"url"`
	Trips []ListedTrip `json:"trips"`
}

// ListedTrip is one of the person's. Album is whether they may put photos in its album from here.
type ListedTrip struct {
	TripName
	Album bool `json:"album"`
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
	// Polls are those still open.
	Polls []PollName `json:"polls"`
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

// PollName is a poll of a trip in a list.
type PollName struct {
	ID       string `json:"id"`
	Question string `json:"question"`
}

// Poll is a poll of a trip, as the person asking sees it. With Dates its options are days; without, its only option is
// the question, answered yes or no.
type Poll struct {
	PollName
	Trip    TripName     `json:"trip"`
	Dates   bool         `json:"dates"`
	Options []PollOption `json:"options"`
	Closed  bool         `json:"closed"`
	// Chosen is the option picked when it was closed, "" for none.
	Chosen string `json:"chosen"`
	// Waiting are the names of the others who haven't answered it all.
	Waiting []string `json:"waiting"`
	// CanAnswer is whether an admin lets this app send answers.
	CanAnswer bool `json:"can_answer"`
}

// PollOption is one of a poll's: how many said what, and Mine, the person's own answer, "" for none yet.
type PollOption struct {
	ID     string `json:"id"`
	Starts string `json:"starts"`
	Ends   string `json:"ends"`
	Yes    int    `json:"yes"`
	Maybe  int    `json:"maybe"`
	No     int    `json:"no"`
	Mine   string `json:"mine"`
}

// TripsApp is kipitogether, asked as a person: a trip they aren't in is ErrNotFound.
type TripsApp interface {
	// Trips is nil when there is no kipitogether here, or none they may use.
	Trips(ctx context.Context, as Asker) (*Trips, error)
	Trip(ctx context.Context, as Asker, id string) (Trip, error)
	Hike(ctx context.Context, as Asker, trip, id string) (Hike, error)
	Poll(ctx context.Context, as Asker, trip, id string) (Poll, error)
	// AnswerPoll gives the person's answers to the options named: "yes", "no", or "maybe" for dates.
	AnswerPoll(ctx context.Context, as Asker, trip, id string, answers map[string]string) error
	// AddPhoto puts a photo, as it came, in the album of one of the person's trips. One it has already isn't added twice.
	AddPhoto(ctx context.Context, as Asker, trip string, photo io.Reader) error
}
