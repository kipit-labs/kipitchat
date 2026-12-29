package linkpreview

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// site is a site at a local address the Reader is let through to, and that Reader.
func site(t *testing.T, h http.HandlerFunc) (*Reader, string) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return New(nil, netip.MustParseAddrPort(strings.TrimPrefix(srv.URL, "http://"))), srv.URL
}

func page(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, body)
}

// Only addresses anyone can reach, on the web's ports: none of a private network, a cloud's metadata, this server, nor
// one written as another kind of address.
func TestGuard(t *testing.T) {
	g := guard{own: []netip.Addr{netip.MustParseAddr("8.8.4.4")}}
	for address, ok := range map[string]bool{
		"93.184.215.14:443": true, "93.184.215.14:80": true, "[2606:4700::1111]:443": true, "[::ffff:93.184.215.14]:443": true,
		"93.184.215.14:22": false, "93.184.215.14:8080": false, "[2606:4700::1111]:6379": false,
		"127.0.0.1:80": false, "127.9.9.9:80": false, "0.0.0.0:80": false, "0.1.2.3:80": false, "[::1]:80": false, "[::]:80": false,
		"10.0.0.1:80": false, "172.16.0.1:80": false, "192.168.1.1:443": false, "100.64.0.1:80": false, "[fd00::1]:80": false,
		"169.254.169.254:80": false, "[fe80::1]:80": false, "[fe80::1%eth0]:80": false, "[2606:4700::1111%eth0]:80": false, "[fd00:ec2::254]:80": false,
		"[::ffff:127.0.0.1]:80": false, "[::ffff:10.0.0.1]:80": false, "[::127.0.0.1]:80": false,
		"[64:ff9b::a00:1]:80": false, "[64:ff9b:1::a00:1]:80": false, "[2002:a00:1::]:80": false, "[2001:0:a00:1::]:80": false,
		"192.0.0.8:80": false, "192.0.2.1:80": false, "198.18.0.1:80": false, "198.51.100.1:80": false, "203.0.113.1:80": false,
		"224.0.0.1:80": false, "240.0.0.1:80": false, "255.255.255.255:80": false, "[ff02::1]:80": false, "[2001:db8::1]:80": false,
		"8.8.4.4:443": false, "localhost:80": false,
	} {
		if err := g.control("tcp", address, nil); (err == nil) != ok {
			t.Errorf("%s: %v", address, err)
		}
	}
}

// What isn't a plain web URL is refused before anything is looked up, and a name or an address that leads inside is as
// the socket connects, however it is written.
func TestLinksInside(t *testing.T) {
	var hits atomic.Int32
	inside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		page(w, "<title>secret</title>")
	}))
	defer inside.Close()
	port := inside.URL[strings.LastIndex(inside.URL, ":")+1:]
	r := New(nil, netip.AddrPort{})
	for _, link := range []string{inside.URL, "http://localhost:" + port, "http://localhost/", "http://127.1/", "http://0x7f000001/", "http://2130706433/",
		"http://[::1]/", "http://[::ffff:127.0.0.1]/", "http://0/", "http://user:pass@93.184.215.14/", "ftp://93.184.215.14/", "file:///etc/passwd",
		"gopher://127.0.0.1:6379/_INFO", "http:///", "//93.184.215.14/", "http://93.184.215.14:22/", ":"} {
		if _, err := r.Page(t.Context(), link); err == nil {
			t.Errorf("%s was read", link)
		}
		if f, err := r.Picture(t.Context(), link); err == nil {
			f.Close()
			t.Errorf("%s was read as a picture", link)
		}
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("%d requests came inside", n)
	}
}

// Each redirect is checked as the link was: none leads inside, to another scheme or port, nor for ever.
func TestRedirects(t *testing.T) {
	var hits atomic.Int32
	inside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); page(w, "<title>secret</title>") }))
	defer inside.Close()
	port := inside.URL[strings.LastIndex(inside.URL, ":")+1:]
	r, base := site(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") != "" || r.Header.Get("Cookie") != "" {
			t.Errorf("headers %v", r.Header)
		}
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "1", Path: "/"})
		switch r.URL.Path {
		case "/to":
			http.Redirect(w, r, r.URL.Query().Get("u"), http.StatusFound)
		case "/1", "/2", "/3", "/4":
			http.Redirect(w, r, fmt.Sprintf("/%d", r.URL.Path[1]-'0'-1), http.StatusMovedPermanently)
		default:
			page(w, "<title>there</title>")
		}
	})
	if p, err := r.Page(t.Context(), base+"/3"); err != nil || p.Title != "there" {
		t.Errorf("three redirects: %+v, %v", p, err)
	}
	for _, link := range []string{"/4", "/to?u=" + inside.URL, "/to?u=http://localhost:" + port, "/to?u=http://localhost/", "/to?u=http://169.254.169.254/latest/meta-data",
		"/to?u=file:///etc/passwd", "/to?u=http://a:b@93.184.215.14/"} {
		if p, err := r.Page(t.Context(), base+link); err == nil {
			t.Errorf("%s led to %+v", link, p)
		}
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("%d requests came inside", n)
	}
}

// A proxy set for the server would connect in the guard's place: it isn't used.
func TestNoProxy(t *testing.T) {
	if r := New(nil, netip.AddrPort{}); r.http.Transport.(*http.Transport).Proxy != nil {
		t.Error("links go through a proxy")
	}
}

// Little is read, whatever a page sends: an endless one is cut, one that inflates too; a slow one ends with the context.
func TestHostilePages(t *testing.T) {
	var sent atomic.Int64
	r, base := site(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/endless":
			w.Header().Set("Content-Type", "text/html")
			for r.Context().Err() == nil {
				n, err := w.Write(bytes.Repeat([]byte("<p>"), 10_000))
				if sent.Add(int64(n)); err != nil {
					return
				}
			}
		case "/bomb":
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Encoding", "gzip")
			z := gzip.NewWriter(w)
			_, _ = z.Write(bytes.Repeat([]byte(" "), 200<<20))
			_, _ = io.WriteString(z, "<title>far</title>")
			_ = z.Close()
		case "/slow":
			w.Header().Set("Content-Type", "text/html")
			_ = http.NewResponseController(w).Flush()
			<-r.Context().Done()
		case "/headers":
			w.Header().Set("X-Big", strings.Repeat("x", 100<<10))
			page(w, "<title>big</title>")
		case "/picture":
			w.Header().Set("Content-Length", strconv.Itoa(maxPicture+1))
			_, _ = w.Write(make([]byte, maxPicture+1))
		case "/long-picture":
			_ = http.NewResponseController(w).Flush() // no length said
			_, _ = w.Write(make([]byte, maxPicture+100))
		case "/pdf":
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = io.WriteString(w, "<title>no page</title>")
		default:
			http.NotFound(w, r)
		}
	})
	for _, path := range []string{"/endless", "/bomb", "/headers", "/pdf", "/gone"} {
		if p, err := r.Page(t.Context(), base+path); err == nil {
			t.Errorf("%s: %+v", path, p)
		}
	}
	if n := sent.Load(); n > 20<<20 { // what the sockets' buffers hold, beyond what is read
		t.Errorf("%d bytes sent for an endless page", n)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := r.Page(ctx, base+"/slow"); err == nil {
		t.Error("a page that never comes was read")
	}
	if _, err := r.Picture(t.Context(), base+"/picture"); !errors.Is(err, domain.ErrPictureTooBig) {
		t.Errorf("a big picture: %v", err)
	}
	f, err := r.Picture(t.Context(), base+"/long-picture")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if n, _ := io.Copy(io.Discard, f); n != maxPicture {
		t.Errorf("read %d bytes of a picture", n)
	}
}
