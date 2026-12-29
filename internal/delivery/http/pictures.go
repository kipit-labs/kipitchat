package http

import (
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/kipit-labs/kipitid/accounts/accountshttp"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/messages"
)

// formRoom is what a form holds beside its file: the message and the parts' heads.
const formRoom = 1 << 17

// mountPictures serves the messages' pictures and other files: sending a message with one, by send, and the file. Under
// /api, which the service worker never caches.
func (a *API) mountPictures(mux *http.ServeMux, m *messages.Service, send func(http.ResponseWriter, *http.Request, messages.Draft)) {
	upload := func(name string, limit int64, last time.Duration) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(last)) // not every writer has one
			r.Body = http.MaxBytesReader(w, r.Body, limit+formRoom)
			// A refusal is answered before the file is read: the rest is, or the browser sees a cut connection instead.
			defer func() { _, _ = io.Copy(io.Discard, r.Body) }()
			in, err := fileDraft(r, name)
			if err != nil {
				a.fail(w, err)
				return
			}
			send(w, r, in)
		}
	}
	mux.HandleFunc("POST /api/channels/{id}/pictures", upload("picture", domain.MaxPictureBytes, messages.PictureTime))
	mux.HandleFunc("POST /api/channels/{id}/files", upload("file", m.MaxFile(), messages.FileTime))
	serve := func(w http.ResponseWriter, r *http.Request, f io.ReadSeekCloser, id string) {
		defer f.Close()
		h := w.Header()
		h.Set("ETag", `"`+id+`"`)
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		http.ServeContent(w, r, "", time.Time{}, f)
	}
	show := func(w http.ResponseWriter, r *http.Request, p domain.Picture, f io.ReadSeekCloser, id string) {
		w.Header().Set("Content-Type", p.Type)
		// Kept by the browser, but asked for each time: gone from the channel, or its reader, it shows no more.
		w.Header().Set("Cache-Control", "private, no-cache")
		serve(w, r, f, id)
	}
	mux.HandleFunc("GET /api/channels/{id}/pictures/{msg}", func(w http.ResponseWriter, r *http.Request) {
		p, f, err := m.Picture(r.Context(), a.me(r), r.PathValue("id"), r.PathValue("msg"))
		if err != nil {
			a.fail(w, err)
			return
		}
		show(w, r, p, f, r.PathValue("msg"))
	})
	mux.HandleFunc("GET /api/channels/{id}/previews/{msg}", func(w http.ResponseWriter, r *http.Request) {
		p, f, err := m.PreviewPicture(r.Context(), a.me(r), r.PathValue("id"), r.PathValue("msg"))
		if err != nil {
			a.fail(w, err)
			return
		}
		show(w, r, *p.Picture, f, p.PictureID)
	})
	mux.HandleFunc("GET /api/channels/{id}/files/{msg}", func(w http.ResponseWriter, r *http.Request) {
		file, f, err := m.File(r.Context(), a.me(r), r.PathValue("id"), r.PathValue("msg"))
		if err != nil {
			a.fail(w, err)
			return
		}
		// Whatever it is, it is saved, never opened in the app's origin: a page or an SVG would run there as the reader.
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.Name}))
		w.Header().Set("Cache-Control", "private, no-store")
		serve(w, r, f, r.PathValue("msg"))
	})
}

// fileDraft reads a form of two parts, in order: message, its JSON, and kind (picture or file), the file, left to be
// streamed.
func fileDraft(r *http.Request, kind string) (d messages.Draft, err error) {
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
	file := part(kind)
	switch {
	case file == nil:
		return d, accountshttp.ErrBody
	case kind == "picture":
		d.Picture = file
	default:
		// Browsers write a quote in a name as %22, and nothing else so.
		d.File, d.FileName = file, strings.ReplaceAll(file.FileName(), "%22", `"`)
	}
	return d, nil
}
