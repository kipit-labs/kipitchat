package klipy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const key = "secret-app-key"

// fake is a KLIPY: its API under /api/v1/{key}, and its media under /media. media gives each slug's medium file
// URL (the others are under /media too); a slug not there is unknown.
type fake struct {
	*httptest.Server
	media map[string]string
	// typ and body are what /media answers; asked counts the API calls.
	typ, body string
	asked     atomic.Int32
	formats   string // the format_filter asked last
}

func newFake(t *testing.T) *fake {
	f := &fake{media: map[string]string{}, typ: "image/webp", body: "RIFFwebp"}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/media/") {
			w.Header().Set("Content-Type", f.typ)
			w.Header().Set("Content-Length", fmt.Sprint(len(f.body)))
			_, _ = io.WriteString(w, f.body)
			return
		}
		f.asked.Add(1)
		f.formats = r.URL.Query().Get("format_filter")
		if !strings.HasPrefix(r.URL.Path, "/api/v1/"+key+"/gifs/") {
			http.NotFound(w, r)
			return
		}
		slugs := []string{"cat-dance", "ad-slot"}
		if s := r.URL.Query().Get("slugs"); s != "" {
			slugs = []string{s}
		}
		var data []map[string]any
		for _, s := range slugs {
			md, ok := f.media[s]
			if !ok {
				continue
			}
			typ := "gif"
			if s == "ad-slot" {
				typ = "ad"
			}
			data = append(data, map[string]any{"slug": s, "title": "Title " + s, "type": typ, "file": map[string]any{
				"md": map[string]any{"webp": map[string]any{"url": md, "width": 498, "height": 280},
					"jpg": map[string]any{"url": f.URL + "/media/" + s + ".jpg", "width": 498, "height": 280}},
				"sm": map[string]any{"gif": map[string]any{"url": f.URL + "/media/" + s + "-sm.gif", "width": 220, "height": 124}},
			}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": true, "data": map[string]any{"data": data}})
	}))
	t.Cleanup(f.Close)
	f.media["cat-dance"] = f.URL + "/media/cat-dance.webp"
	f.media["ad-slot"] = f.URL + "/media/ad.webp"
	return f
}

func client(t *testing.T, f *fake) *Client {
	c, err := New(key, f.URL)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func read(t *testing.T, m domain.GIFMedia) (string, error) {
	t.Helper()
	defer m.Body.Close()
	b, err := io.ReadAll(m.Body)
	return string(b), err
}

func TestSearchAndGIF(t *testing.T) {
	f := newFake(t)
	c := client(t, f)
	got, err := c.Search(context.Background(), "", 1)
	// All of KLIPY's results, in its order: its terms forbid filtering them.
	want := []domain.GIF{{Slug: "cat-dance", Width: 498, Height: 280, Title: "Title cat-dance"},
		{Slug: "ad-slot", Width: 498, Height: 280, Title: "Title ad-slot"}}
	if err != nil || len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("trending: %v %v", got, err)
	}
	if f.formats != "webp,jpg,gif" {
		t.Errorf("formats asked: %q", f.formats)
	}
	if g, err := c.GIF(context.Background(), "cat-dance"); err != nil || g != want[0] {
		t.Errorf("GIF: %v %v", g, err)
	}
	if _, err := c.GIF(context.Background(), "no-such"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown GIF: %v", err)
	}
}

// Media streams the GIF's files from the provider's host: animated (webp, else gif) and still.
func TestMedia(t *testing.T) {
	f := newFake(t)
	c := client(t, f)
	for _, file := range []string{domain.GIFMedium, domain.GIFMediumStill, domain.GIFSmall} {
		m, err := c.Media(context.Background(), "cat-dance", file)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if body, err := read(t, m); err != nil || body != "RIFFwebp" || m.Type != "image/webp" {
			t.Errorf("%s: %q %v %q", file, body, err, m.Type)
		}
	}
	if _, err := c.Media(context.Background(), "cat-dance", domain.GIFSmallStill); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a file the GIF hasn't: %v", err)
	}
	// Found by the search before: the provider isn't asked again.
	asked := f.asked.Load()
	if m, err := c.Media(context.Background(), "cat-dance", domain.GIFMedium); err == nil {
		m.Body.Close()
	}
	if f.asked.Load() != asked {
		t.Errorf("asked the API again for a GIF it knows")
	}
}

// A media URL off the provider's media hosts is never fetched, whatever the provider says: another host, a redirect
// to one, another scheme.
func TestMediaStaysOnTheProvidersHosts(t *testing.T) {
	var reached atomic.Int32
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached.Add(1)
		w.Header().Set("Content-Type", "image/gif")
		_, _ = io.WriteString(w, "secret")
	}))
	defer internal.Close()
	f := newFake(t)
	for name, u := range map[string]string{
		"another host":     internal.URL + "/x.webp",
		"the metadata API": "http://169.254.169.254/latest/meta-data/",
		"another scheme":   "file:///etc/passwd",
		"a host lookalike": strings.Replace(f.URL, "127.0.0.1", "127.0.0.1.evil.example", 1) + "/x.webp",
	} {
		t.Run(name, func(t *testing.T) {
			f.media["evil"] = u
			c := client(t, f)
			if m, err := c.Media(context.Background(), "evil", domain.GIFMedium); err == nil {
				m.Body.Close()
				t.Errorf("fetched %s", u)
			}
		})
	}
	if reached.Load() != 0 {
		t.Errorf("the internal server was reached %d times", reached.Load())
	}
}

func TestRedirectsStayOnTheProvidersHosts(t *testing.T) {
	var reached atomic.Int32
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached.Add(1)
		w.Header().Set("Content-Type", "image/gif")
	}))
	defer internal.Close()
	f := newFake(t)
	h := f.Config.Handler
	f.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/media/away.webp":
			http.Redirect(w, r, internal.URL+"/x.webp", http.StatusFound)
		case "/media/home.webp":
			http.Redirect(w, r, "/media/cat-dance.webp", http.StatusFound)
		default:
			h.ServeHTTP(w, r)
		}
	})
	c := client(t, f)
	f.media["away"], f.media["home"] = f.URL+"/media/away.webp", f.URL+"/media/home.webp"
	if m, err := c.Media(context.Background(), "away", domain.GIFMedium); err == nil {
		m.Body.Close()
		t.Error("followed a redirect to another host")
	}
	if reached.Load() != 0 {
		t.Error("the other host was reached")
	}
	m, err := c.Media(context.Background(), "home", domain.GIFMedium)
	if err != nil {
		t.Fatalf("a redirect on the provider's host: %v", err)
	}
	if body, _ := read(t, m); body != "RIFFwebp" {
		t.Errorf("redirected body %q", body)
	}
}

// What the provider's media host answers must be an image of at most MaxMedia bytes.
func TestMediaTypeAndSize(t *testing.T) {
	f := newFake(t)
	c := client(t, f)
	f.typ = "text/html"
	if m, err := c.Media(context.Background(), "cat-dance", domain.GIFMedium); err == nil {
		m.Body.Close()
		t.Error("served text/html")
	}
	f.typ, f.body = "image/gif", strings.Repeat("x", MaxMedia+1)
	if m, err := c.Media(context.Background(), "cat-dance", domain.GIFMedium); !errors.Is(err, domain.ErrNotFound) {
		if err == nil {
			m.Body.Close()
		}
		t.Errorf("a file over the cap, its length said: %v", err)
	}
	// Streamed without a length (chunked), it stops at the cap.
	h := f.Config.Handler
	f.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/media/cat-dance.webp" {
			w.Header().Set("Content-Type", "image/gif")
			for range MaxMedia/4096 + 2 {
				_, _ = w.Write(make([]byte, 4096))
				w.(http.Flusher).Flush()
			}
			return
		}
		h.ServeHTTP(w, r)
	})
	m, err := c.Media(context.Background(), "cat-dance", domain.GIFMedium)
	if err != nil {
		t.Fatal(err)
	}
	if body, err := read(t, m); !errors.Is(err, errTooBig) || len(body) != MaxMedia {
		t.Errorf("chunked: %d bytes, %v", len(body), err)
	}
}

// The key, in the API's URL, never shows in an error.
func TestErrorsHideTheKey(t *testing.T) {
	c, err := New(key, "http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Search(context.Background(), "cats", 1); err == nil || strings.Contains(err.Error(), key) {
		t.Errorf("error %v", err)
	}
	f := newFake(t)
	f.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) })
	if _, err := client(t, f).Search(context.Background(), "", 1); err == nil || strings.Contains(err.Error(), key) {
		t.Errorf("error %v", err)
	}
}

// Without a base, or with KLIPY's own (a trailing slash or not), media come only from KLIPY's hosts, over https.
func TestKlipysMediaHosts(t *testing.T) {
	for _, base := range []string{"", DefaultURL, DefaultURL + "/"} {
		t.Run(base, func(t *testing.T) { klipysMediaHosts(t, base) })
	}
	if _, err := New(key, "ftp://example.com"); err == nil {
		t.Error("an ftp base")
	}
}

func klipysMediaHosts(t *testing.T, base string) {
	c, err := New(key, base)
	if err != nil {
		t.Fatal(err)
	}
	for u, ok := range map[string]bool{
		"https://static.klipy.com/ii/a/b.webp":    true,
		"https://static2.klipy.com/ii/a/b.webp":   true,
		"http://static.klipy.com/ii/a/b.webp":     false,
		"https://static.klipy.com.evil.example/a": false,
		"https://evil.example/static.klipy.com":   false,
		"https://api.klipy.com/a.webp":            false,
		"https://static.klipy.com:8443/ii/a.webp": false,
		"https://xstatic.klipy.com/ii/a/b.webp":   false,
	} {
		p, _ := url.Parse(u)
		if c.media(p) != ok {
			t.Errorf("%s: %v", u, !ok)
		}
	}
}

// KLIPY's client dials public addresses only: none inside kipitchat's network, whatever a host resolves to.
func TestOnlyPublicAddresses(t *testing.T) {
	for a, ok := range map[string]bool{
		"151.101.1.1:443": true, "[2606:4700::1]:443": true,
		"127.0.0.1:443": false, "[::1]:443": false, "10.0.0.5:443": false, "172.16.3.4:443": false,
		"192.168.1.1:443": false, "169.254.169.254:80": false, "[fe80::1]:443": false, "100.64.0.1:443": false,
		"100.127.255.254:443": false, "0.0.0.0:443": false, "[::]:443": false, "224.0.0.1:443": false,
		"[fd00::1]:443": false, "[::ffff:10.0.0.1]:443": false, "255.255.255.255:443": false,
	} {
		if err := public("tcp", a, nil); (err == nil) != ok {
			t.Errorf("%s: %v", a, err)
		}
	}
	// KLIPY's own client won't reach a server on loopback; a fake KLIPY's (tests) may.
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	c, err := New(key, "")
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.http.Get(srv.URL)
	if err == nil {
		_ = res.Body.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "isn't a public address") {
		t.Errorf("KLIPY's client reached %s: %v", srv.URL, err)
	}
}

// Many asking at once for a GIF the cache forgot make one call to KLIPY, and a slug KLIPY hasn't isn't asked about
// again for a minute.
func TestOneLookupAtATime(t *testing.T) {
	f := newFake(t)
	release := make(chan struct{})
	var items atomic.Int32
	h := f.Config.Handler
	f.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/gifs/items") {
			items.Add(1)
			<-release
		}
		h.ServeHTTP(w, r)
	})
	c := client(t, f) // a fresh client: it knows no GIF
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for range 20 {
		wg.Go(func() {
			m, err := c.Media(context.Background(), "cat-dance", domain.GIFMedium)
			if err == nil {
				m.Body.Close()
			}
			errs <- err
		})
	}
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	if n := items.Load(); n != 1 {
		t.Errorf("%d calls to KLIPY for one forgotten GIF", n)
	}

	now := time.Now()
	c.now = func() time.Time { return now }
	for range 3 {
		if _, err := c.Media(context.Background(), "no-such", domain.GIFMedium); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("a slug KLIPY hasn't: %v", err)
		}
	}
	if n := items.Load(); n != 2 {
		t.Errorf("%d calls to KLIPY, want 2: a missing slug asked once", n)
	}
	now = now.Add(missingFor + time.Second)
	_, _ = c.Media(context.Background(), "no-such", domain.GIFMedium)
	if n := items.Load(); n != 3 {
		t.Errorf("%d calls to KLIPY, want 3: asked again after a minute", n)
	}
}
