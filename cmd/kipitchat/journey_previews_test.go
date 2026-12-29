package main

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
	"github.com/kipit-labs/kipitchat/internal/domain"
)

type previewFrame struct {
	ID        string
	ChannelID string `json:"channel_id"`
	Preview   *domain.Preview
}

// garden is a site with a page about roses, at the one local address the app is let through to.
func garden(t *testing.T) (url string, asked *atomic.Int32) {
	t.Helper()
	asked = &atomic.Int32{}
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewGray(image.Rect(0, 0, 120, 63))); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		switch r.URL.Path {
		case "/roses":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<title>Roses &lt;3</title><meta name="description" content="How to prune"><meta property="og:image" content="/r.png">`)
		case "/r.png":
			_, _ = w.Write(pic.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL, asked
}

// A link gets its page's preview, live, for those in the channel alone, its picture through the app. Its sender takes it
// away for everyone; it goes with its message.
func TestJourneyLinkPreviews(t *testing.T) {
	t.Parallel()
	site, _ := garden(t)
	app := newTestAppWith(t, func(c *config.Config) {
		c.LinkPreviews, c.LinkPreviewTestAddr = true, netip.MustParseAddrPort(strings.TrimPrefix(site, "http://"))
	})
	ana := app.setUp(t)
	bo, cy := app.join(t, ana, "bo@kipitchat.test", "Bo"), app.join(t, ana, "cy@kipitchat.test", "Cy")
	var c community
	want(t, "create", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &c), http.StatusCreated)
	i := newInvite(t, ana, c.ID, map[string]int{})
	joins(t, bo, i.Code)
	joins(t, cy, i.Code)
	den := privateChannel(t, ana, c.ID, "text")
	want(t, "bo in it", ana.do("PUT", "/api/channels/"+den+"/members/"+userID(t, bo), nil, nil), http.StatusNoContent)
	bos, cys := bo.socket(), cy.socket()

	m := say(t, bo, den, "see "+site+"/roses", "")
	bos.expect(ws.MessageNew, nil) // before its preview
	var f previewFrame
	bos.expect(ws.MessagePreview, &f)
	p := f.Preview
	if f.ID != m.ID || f.ChannelID != den || p == nil || p.URL != site+"/roses" || p.Site != "127.0.0.1" || p.Title != "Roses <3" || p.Text != "How to prune" ||
		p.Picture == nil || *p.Picture != (domain.Picture{Type: "image/png", Width: 120, Height: 63}) {
		t.Fatalf("told %+v %+v", f, p)
	}
	var ms []struct{ Preview *domain.Preview }
	want(t, "history", ana.do("GET", "/api/channels/"+den+"/messages", nil, &ms), http.StatusOK)
	if len(ms) != 1 || ms[0].Preview == nil || ms[0].Preview.Title != "Roses <3" {
		t.Errorf("history %+v", ms)
	}
	pic, preview := "/api/channels/"+den+"/previews/"+m.ID, "/api/channels/"+den+"/messages/"+m.ID+"/preview"
	r := ana.do("GET", pic, nil, nil)
	want(t, "its picture", r, http.StatusOK)
	if h := r.header; h.Get("Content-Type") != "image/png" || h.Get("ETag") != `"`+p.PictureID+`"` || h.Get("Content-Security-Policy") != "default-src 'none'; sandbox" {
		t.Errorf("headers %v", h)
	}
	want(t, "kept out, its picture", cy.do("GET", pic, nil, nil), http.StatusNotFound)
	want(t, "kept out, removing it", cy.do("DELETE", preview, nil, nil), http.StatusNotFound)
	want(t, "not the sender", ana.do("DELETE", preview, nil, nil), http.StatusForbidden, "not_allowed")

	want(t, "remove", bo.do("DELETE", preview, nil, nil), http.StatusNoContent)
	f = previewFrame{Preview: &domain.Preview{}}
	bos.expect(ws.MessagePreview, &f)
	if f.ID != m.ID || f.Preview != nil {
		t.Errorf("told removed: %+v", f)
	}
	want(t, "its picture, removed", ana.do("GET", pic, nil, nil), http.StatusNotFound)
	if got := app.files(t); len(got) != 0 {
		t.Errorf("files left: %v", got)
	}

	want(t, "another link", bo.do("PATCH", "/api/channels/"+den+"/messages/"+m.ID, map[string]string{"body": site + "/roses?again"}, nil), http.StatusOK)
	bos.expect(ws.MessageEdit, nil)
	bos.expect(ws.MessagePreview, &f)
	if f.Preview == nil || len(app.files(t)) != 1 {
		t.Errorf("edited: %+v, files %v", f, app.files(t))
	}
	want(t, "delete", ana.do("DELETE", "/api/channels/"+den+"/messages/"+m.ID, nil, nil), http.StatusNoContent)
	if got := app.files(t); len(got) != 0 {
		t.Errorf("files left with the message gone: %v", got)
	}
	// Kept out of the channel, cy heard nothing of it.
	gen := general(t, ana, c.ID)
	say(t, ana, gen, "hi", "")
	cys.expect(ws.MessageNew, nil)
}

// Links the server can't read, or mustn't, leave their messages as they are; off, as it is unless turned on, none is read.
func TestJourneyLinkPreviewsRefused(t *testing.T) {
	t.Parallel()
	site, asked := garden(t)
	inside, told := garden(t)
	app := newTestAppWith(t, func(c *config.Config) {
		c.LinkPreviews, c.LinkPreviewTestAddr = true, netip.MustParseAddrPort(strings.TrimPrefix(site, "http://"))
	})
	off := newTestApp(t)
	for _, a := range []*testApp{app, off} {
		ana := a.setUp(t)
		var c community
		want(t, "create", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &c), http.StatusCreated)
		gen := general(t, ana, c.ID)
		tab := ana.socket()
		say(t, ana, gen, inside+"/roses", "")
		say(t, ana, gen, site+"/gone", "")
		say(t, ana, gen, site+"/roses", "")
		for range 3 {
			tab.expect(ws.MessageNew, nil)
		}
		if a == off {
			break
		}
		tab.expect(ws.MessagePreview, nil)
		for end := time.Now().Add(5 * time.Second); asked.Load() < 3 && time.Now().Before(end); { // the page gone may be asked for last
			time.Sleep(time.Millisecond)
		}
	}
	if n := asked.Load(); n != 3 || told.Load() != 0 {
		t.Errorf("asked %d times, want two pages and a picture; inside %d", n, told.Load())
	}
}
