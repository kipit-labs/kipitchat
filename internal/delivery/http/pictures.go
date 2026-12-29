package http

import (
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"time"

	"github.com/kipit-labs/kipitid/accounts/accountshttp"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/messages"
)

// mountPictures serves the messages' pictures: sending a message with one, by send, and its file. Under /api, which the
// service worker never caches.
func (a *API) mountPictures(mux *http.ServeMux, m *messages.Service, send func(http.ResponseWriter, *http.Request, messages.Draft)) {
	mux.HandleFunc("POST /api/channels/{id}/pictures", func(w http.ResponseWriter, r *http.Request) {
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(messages.PictureTime)) // not every writer has one
		r.Body = http.MaxBytesReader(w, r.Body, domain.MaxPictureBytes+1<<17)
		// A refusal is answered before the picture is read: the rest is, or the browser sees a cut connection instead.
		defer func() { _, _ = io.Copy(io.Discard, r.Body) }()
		in, err := pictureDraft(r)
		if err != nil {
			a.fail(w, err)
			return
		}
		send(w, r, in)
	})
	mux.HandleFunc("GET /api/channels/{id}/pictures/{msg}", func(w http.ResponseWriter, r *http.Request) {
		p, f, err := m.Picture(r.Context(), a.me(r), r.PathValue("id"), r.PathValue("msg"))
		if err != nil {
			a.fail(w, err)
			return
		}
		defer f.Close()
		h := w.Header()
		h.Set("Content-Type", p.Type)
		// Kept by the browser, but asked for each time: gone from the channel, or its reader, it shows no more.
		h.Set("Cache-Control", "private, no-cache")
		h.Set("ETag", `"`+r.PathValue("msg")+`"`)
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		http.ServeContent(w, r, "", time.Time{}, f)
	})
}

// pictureDraft reads a form of two parts, in order: message, its JSON, and picture, the file, left to be streamed.
func pictureDraft(r *http.Request) (d messages.Draft, err error) {
	form, err := r.MultipartReader()
	if err != nil {
		return d, accountshttp.ErrBody
	}
	part := func(name string) *multipart.Part {
		p, err := form.NextPart()
		if err != nil || p.FormName() != name {
			return nil
		}
		return p
	}
	msg := part("message")
	if msg == nil {
		return d, accountshttp.ErrBody
	}
	dec := json.NewDecoder(io.LimitReader(msg, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return d, accountshttp.ErrBody
	}
	picture := part("picture")
	if picture == nil {
		return d, accountshttp.ErrBody
	}
	d.Picture = picture
	return d, nil
}
