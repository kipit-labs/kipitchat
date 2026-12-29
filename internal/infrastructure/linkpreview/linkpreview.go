// Package linkpreview reads the pages people link to, for their previews. The links are anyone's, so it trusts none: it
// connects to public addresses only (dial.go), reads little and briefly, and runs nothing.
package linkpreview

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const (
	// maxPage is how much of a page is read: what it says of itself is at its start, but for some after long scripts.
	maxPage = 1 << 20
	// maxPicture is the largest picture's file taken.
	maxPicture = 2 << 20
	// maxRedirects is how many redirects are followed.
	maxRedirects = 3
	// stepTime is how long connecting, the TLS handshake and the first byte may take, each; the caller's context bounds it all.
	stepTime = 3 * time.Second
)

// Reader reads pages and their pictures.
type Reader struct {
	http *http.Client
	test netip.AddrPort
}

var _ domain.PageReader = (*Reader)(nil)

// New is a Reader that also refuses own, this server's addresses its interfaces don't have. test, if valid, is an
// address it reaches whatever it is: a test's own server.
func New(own []netip.Addr, test netip.AddrPort) *Reader {
	r := &Reader{test: test}
	g := guard{own: own, test: test}
	r.http = &http.Client{
		Transport: &http.Transport{
			// No Proxy: one would connect in the guard's place.
			DialContext:            (&net.Dialer{Timeout: stepTime, Control: g.control}).DialContext,
			TLSHandshakeTimeout:    stepTime,
			ResponseHeaderTimeout:  stepTime,
			MaxResponseHeaderBytes: 64 << 10,
			DisableKeepAlives:      true,
			ForceAttemptHTTP2:      true,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			req.Header.Del("Referer")
			if len(via) > maxRedirects {
				return errors.New("linkpreview: too many redirects")
			}
			return r.check(req.URL)
		},
	}
	return r
}

// check refuses, before anything is looked up, a URL that isn't a plain web one.
func (r *Reader) check(u *url.URL) error {
	port := u.Port()
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil ||
		port != "" && port != "80" && port != "443" && (!r.test.IsValid() || u.Host != r.test.String()) {
		return fmt.Errorf("linkpreview: %q isn't a web URL", u.Redacted())
	}
	return nil
}

// get asks for link, answered 200.
func (r *Reader) get(ctx context.Context, link, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	if err := r.check(req.URL); err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; kipitchat-link-preview-bot/1.0)")
	res, err := r.http.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("linkpreview: answered %d", res.StatusCode)
	}
	return res, nil
}

func (r *Reader) Page(ctx context.Context, link string) (domain.Page, error) {
	res, err := r.get(ctx, link, "text/html,application/xhtml+xml")
	if err != nil {
		return domain.Page{}, err
	}
	defer res.Body.Close()
	typ, params, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if typ != "text/html" && typ != "application/xhtml+xml" {
		return domain.Page{}, fmt.Errorf("linkpreview: a page of type %q", typ)
	}
	p, err := parse(io.LimitReader(res.Body, maxPage), params["charset"])
	if err != nil {
		return p, err
	}
	at := res.Request.URL // where the redirects led
	p.Site = at.Hostname()
	if p.Picture != "" {
		u, err := at.Parse(p.Picture)
		if err != nil || r.check(u) != nil {
			p.Picture = ""
		} else {
			p.Picture = u.String()
		}
	}
	return p, nil
}

func (r *Reader) Picture(ctx context.Context, link string) (io.ReadCloser, error) {
	res, err := r.get(ctx, link, "image/webp,image/png,image/jpeg,image/gif")
	if err != nil {
		return nil, err
	}
	if res.ContentLength > maxPicture {
		res.Body.Close()
		return nil, domain.ErrPictureTooBig
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(res.Body, maxPicture), res.Body}, nil // cut there, it isn't a whole picture: refused as one
}
