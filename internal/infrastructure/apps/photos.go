package apps

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// uploadFor is how long a photo may take to go through, on a phone's connection.
const uploadFor = 10 * time.Minute

// AddPhoto sends the photo on to kipitdocs as it comes, never held whole here. kipitogether says which space the trip is.
func (a *Apps) AddPhoto(ctx context.Context, as domain.Asker, trip string, photo io.Reader) error {
	var ts []listed
	if _, err := a.ask(ctx, as, "/trips", nil, &ts); err != nil {
		return found(err)
	}
	i := slices.IndexFunc(ts, func(t listed) bool { return t.ID == trip && t.album() })
	if i < 0 {
		return domain.ErrNotFound
	}
	err := a.addPhoto(ctx, as, ts[i].Space, photo)
	if errors.Is(err, domain.ErrTripsAway) { // kipitid, or kipitdocs: either way the album is out of reach
		a.log.Warn("kipitdocs isn't answering", "err", err)
		return domain.ErrAlbumAway
	}
	if errors.Is(err, errNone) {
		return domain.ErrAlbumShut
	}
	return err
}

func (a *Apps) addPhoto(ctx context.Context, as domain.Asker, space string, photo io.Reader) error {
	ctx, cancel := context.WithTimeout(ctx, uploadFor)
	defer cancel()
	app, err := a.find(ctx, docs)
	if err != nil {
		return err
	}
	if !app.Write {
		return errNone
	}
	token, err := a.pass(ctx, app, as, true)
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, app.URL+"/api/world/v1/spaces/"+url.PathEscape(space)+"/photos", photo)
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/octet-stream")
	status, err := a.send(r, token, nil)
	var big *http.MaxBytesError
	switch {
	case errors.As(err, &big):
		return domain.ErrAlbumPhoto
	case err != nil:
		return away("no answer", err)
	case status < 300:
		return nil
	case status >= 500:
		return fmt.Errorf("%w: status %d", domain.ErrTripsAway, status)
	case status == http.StatusBadRequest, status == http.StatusRequestEntityTooLarge:
		return domain.ErrAlbumPhoto
	default:
		a.log.Info("kipitdocs refused a photo", "status", status)
		return errNone
	}
}
