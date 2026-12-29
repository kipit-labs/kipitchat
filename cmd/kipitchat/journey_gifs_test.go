package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

// fakeKlipy is a KLIPY with one GIF, "cat-dance", its API under the key "gif-key" and its media beside it.
func fakeKlipy(t *testing.T) *httptest.Server {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/media/") {
			w.Header().Set("Content-Type", "image/webp")
			_, _ = io.WriteString(w, "RIFF-cat")
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/v1/gif-key/gifs/") || r.URL.Query().Get("slugs") == "no-such" {
			_ = json.NewEncoder(w).Encode(map[string]any{"result": true, "data": map[string]any{"data": []any{}}})
			return
		}
		file := func(name string, w, h int) map[string]any {
			return map[string]any{"url": srv.URL + "/media/" + name, "width": w, "height": h}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": true, "data": map[string]any{"data": []any{map[string]any{
			"slug": "cat-dance", "title": "Cat dance", "type": "gif", "file": map[string]any{
				"md": map[string]any{"webp": file("md.webp", 498, 280), "jpg": file("md.jpg", 498, 280)},
				"sm": map[string]any{"webp": file("sm.webp", 220, 124), "jpg": file("sm.jpg", 220, 124)},
			}}}}})
	}))
	t.Cleanup(srv.Close)
	return srv
}

type gif struct {
	Slug          string
	Width, Height int
	Title         string
}

// Members search GIFs and send one, which every member sees with its size; its files come through the server, which
// says how long to keep them. A reply to it says it replies to a GIF. Only the provider's GIFs: a slug it hasn't is
// refused.
func TestJourneyGIFs(t *testing.T) {
	t.Parallel()
	klipy := fakeKlipy(t)
	app := newTestAppWith(t, func(c *config.Config) { c.GIFAPIKey, c.GIFAPIURL = "gif-key", klipy.URL })
	adm := app.setUp(t)
	ana, bo := app.join(t, adm, "ana@kipitchat.test", "Ana"), app.join(t, adm, "bo@kipitchat.test", "Bo")
	var c community
	want(t, "create", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &c), http.StatusCreated)
	joins(t, bo, newInvite(t, ana, c.ID, map[string]int{}).Code)
	gen := general(t, ana, c.ID)

	var state struct{ GIFs bool }
	want(t, "state", bo.do("GET", "/api/auth/state", nil, &state), http.StatusOK)
	if !state.GIFs {
		t.Error("GIFs off in the state")
	}
	var found []gif
	want(t, "trending", bo.do("GET", "/api/gifs", nil, &found), http.StatusOK)
	cat := gif{"cat-dance", 498, 280, "Cat dance"}
	if len(found) != 1 || found[0] != cat {
		t.Fatalf("trending %+v", found)
	}
	want(t, "search", bo.do("GET", "/api/gifs?q=cat&page=2", nil, &found), http.StatusOK)
	want(t, "a page that isn't one", bo.do("GET", "/api/gifs?page=x", nil, nil), http.StatusBadRequest)

	r := bo.do("GET", "/api/gifs/cat-dance/md.webp", nil, nil)
	if r.status != http.StatusOK || string(r.body) != "RIFF-cat" || r.header.Get("Content-Type") != "image/webp" ||
		!strings.HasPrefix(r.header.Get("Cache-Control"), "private") {
		t.Errorf("media: %d %q %v", r.status, r.body, r.header)
	}
	want(t, "a file a GIF hasn't", bo.do("GET", "/api/gifs/cat-dance/x.html", nil, nil), http.StatusNotFound)
	want(t, "an unknown GIF's file", bo.do("GET", "/api/gifs/no-such/md.webp", nil, nil), http.StatusNotFound)

	var m struct {
		message
		GIF *gif
	}
	send := func(d map[string]string) response {
		d["nonce"] = ids.New()
		return bo.do("POST", "/api/channels/"+gen+"/messages", d, &m)
	}
	want(t, "send a GIF", send(map[string]string{"gif": "cat-dance"}), http.StatusCreated)
	if m.GIF == nil || *m.GIF != cat || m.Body != "" {
		t.Fatalf("GIF message %+v", m)
	}
	want(t, "an unknown GIF", send(map[string]string{"gif": "no-such"}), http.StatusBadRequest, "invalid_gif")
	want(t, "a URL for a GIF", send(map[string]string{"gif": "https://evil.example/x.gif"}), http.StatusBadRequest, "invalid_gif")
	want(t, "a GIF with text", send(map[string]string{"gif": "cat-dance", "body": "hi"}), http.StatusBadRequest, "invalid_message")

	var ms []struct {
		message
		GIF     *gif
		ReplyTo *struct{ GIF bool } `json:"reply_to"`
	}
	reply := say(t, ana, gen, "so cute", m.ID)
	want(t, "history", ana.do("GET", "/api/channels/"+gen+"/messages", nil, &ms), http.StatusOK)
	if len(ms) != 2 || ms[0].GIF == nil || *ms[0].GIF != cat || ms[1].ID != reply.ID || ms[1].ReplyTo == nil || !ms[1].ReplyTo.GIF {
		t.Errorf("history %+v", ms)
	}
	want(t, "edit a GIF", bo.do("PATCH", "/api/channels/"+gen+"/messages/"+m.ID, map[string]string{"body": "x"}, nil), http.StatusBadRequest)
}

// Without a key, GIFs are off: the state says so, and searching, the files and sending one are refused.
func TestJourneyGIFsOff(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	var state struct{ GIFs bool }
	want(t, "state", p.member.do("GET", "/api/auth/state", nil, &state), http.StatusOK)
	if state.GIFs {
		t.Error("GIFs on without a key")
	}
	want(t, "search", p.member.do("GET", "/api/gifs", nil, nil), http.StatusNotFound, "gifs_off")
	want(t, "media", p.member.do("GET", "/api/gifs/cat-dance/md.webp", nil, nil), http.StatusNotFound, "gifs_off")
	want(t, "send", p.member.do("POST", "/api/channels/"+gen+"/messages", map[string]string{"nonce": ids.New(), "gif": "cat-dance"}, nil),
		http.StatusNotFound, "gifs_off")
}
