package main

// A photo sent here, put in a trip's album: a server here answers as kipitdocs's /api/world/v1 does.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	kipitid "github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// fakeDocs is kipitdocs, taking photos or answering status; asked is the last request to it.
type fakeDocs struct {
	*httptest.Server
	status int
	asked  string
	photo  []byte
	pass   struct {
		Aud, Sub string
		Write    bool
	}
}

func newDocs(t *testing.T) *fakeDocs {
	f := &fakeDocs{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/world/v1/app" {
			_, _ = io.WriteString(w, `{"app":"kipitdocs"}`)
			return
		}
		_, claims, _ := strings.Cut(r.Header.Get("Authorization"), ".")
		claims, _, _ = strings.Cut(claims, ".")
		raw, _ := base64.RawURLEncoding.DecodeString(claims)
		_ = json.Unmarshal(raw, &f.pass)
		f.asked = r.Method + " " + r.URL.Path
		f.photo, _ = io.ReadAll(r.Body)
		if f.status != 0 {
			w.WriteHeader(f.status)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"p1"}`)
	}))
	t.Cleanup(f.Close)
	return f
}

// post sends a photo to the album of a trip, and says the status and the error's code.
func post(t *testing.T, c *client, trip string, photo []byte) (int, string) {
	t.Helper()
	r, _ := http.NewRequest(http.MethodPost, c.base+"/api/trips/"+trip+"/photos", bytes.NewReader(photo))
	r.Header.Set("Content-Type", "image/jpeg")
	res, err := c.http.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var e struct{ Code string }
	_ = json.NewDecoder(res.Body).Decode(&e)
	return res.StatusCode, e.Code
}

func TestJourneyAlbum(t *testing.T) {
	w, together, docs := connected(t), newTogether(t), newDocs(t)
	w.k.Allow(kipitid.CallableApp{ID: "my-trips", Name: "Trips", URL: together.URL})
	w.k.Allow(kipitid.CallableApp{ID: "my-docs", Name: "Docs", URL: docs.URL, Write: true})
	w.signIn("sub-ana", "Ana")
	w.signIn("sub-bo", "Bo")
	ana, bo := w.from("sub-ana"), w.from("sub-bo")
	photo := bytes.Repeat([]byte("as it was taken"), 1<<18) // 3.75 MB

	var list *domain.Trips
	want(t, "trips", ana.do("GET", "/api/trips", nil, &list), http.StatusOK)
	if len(list.Trips) != 3 || !list.Trips[0].Album || list.Trips[1].Album || list.Trips[2].Album {
		t.Fatalf("albums %+v", list.Trips)
	}
	is := func(what string, c *client, trip string, status int, code string) {
		t.Helper()
		if s, got := post(t, c, trip, photo); s != status || got != code {
			t.Errorf("%s: %d %q, want %d %q", what, s, got, status, code)
		}
	}
	is("ana's", ana, "t1", http.StatusNoContent, "")
	if docs.asked != "POST /api/world/v1/spaces/s1/photos" || !bytes.Equal(docs.photo, photo) ||
		docs.pass.Sub != "sub-ana" || docs.pass.Aud != "my-docs" || !docs.pass.Write {
		t.Errorf("%s of %d bytes as %+v", docs.asked, len(docs.photo), docs.pass)
	}
	docs.asked = ""
	is("one she only sees", ana, "t2", http.StatusNotFound, "not_found")
	is("one kipitdocs doesn't know", ana, "t3", http.StatusNotFound, "not_found")
	is("one that isn't", ana, "nope", http.StatusNotFound, "not_found")
	is("not bo's", bo, "t1", http.StatusNotFound, "not_found")
	if docs.asked != "" {
		t.Errorf("asked %s", docs.asked)
	}
	for status, as := range map[int]struct {
		status int
		code   string
	}{
		http.StatusBadRequest:   {http.StatusBadRequest, "album_photo_refused"},
		http.StatusUnauthorized: {http.StatusForbidden, "album_shut"}, // never there
		http.StatusNotFound:     {http.StatusForbidden, "album_shut"},
		http.StatusBadGateway:   {http.StatusServiceUnavailable, "album_unavailable"},
	} {
		docs.status = status
		is(as.code, ana, "t1", as.status, as.code)
	}
	docs.status = 0
	photo = make([]byte, domain.MaxAlbumPhoto+1)
	is("too big", ana, "t1", http.StatusBadRequest, "album_photo_refused")
}

// An admin lets kipitchat only see what is in kipitdocs: there is no album to add to.
func TestJourneyAlbumToSee(t *testing.T) {
	w, together, docs := connected(t), newTogether(t), newDocs(t)
	w.k.Allow(kipitid.CallableApp{ID: "my-trips", Name: "Trips", URL: together.URL})
	w.k.Allow(kipitid.CallableApp{ID: "my-docs", Name: "Docs", URL: docs.URL})
	w.signIn("sub-ana", "Ana")
	ana := w.from("sub-ana")
	var list *domain.Trips
	want(t, "trips", ana.do("GET", "/api/trips", nil, &list), http.StatusOK)
	if list.Trips[0].Album {
		t.Error("an album to add to")
	}
	if s, code := post(t, ana, "t1", []byte("x")); s != http.StatusForbidden || code != "album_shut" || docs.asked != "" {
		t.Errorf("%d %q, asked %q", s, code, docs.asked)
	}
}
