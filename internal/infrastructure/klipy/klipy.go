// Package klipy is the GIF provider: KLIPY's API (docs.klipy.com), called from the server only, so browsers never
// reach KLIPY and their addresses stay with kipitchat. It searches GIFs, finds one by its slug, and streams a GIF's
// files from KLIPY's media hosts, and nowhere else: each media URL KLIPY gives must be https on a host of its own, and
// so must every redirect, which keeps the proxy from fetching anything else (SSRF).
package klipy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const (
	// DefaultURL is KLIPY's API.
	DefaultURL = "https://api.klipy.com"
	// MaxMedia is the biggest GIF file streamed, in bytes; a message's is a few hundred KB.
	MaxMedia = 8 << 20
	// maxAPI is the biggest API answer read, in bytes.
	maxAPI = 2 << 20
	// PerPage is how many GIFs a search page holds.
	PerPage = 24
	// MaxKnown is how many GIFs' media URLs are kept at most (about 0.5 MB, TestCacheMemory).
	MaxKnown = 1024
	// missingFor is how long a slug KLIPY hasn't stays known as missing.
	missingFor = time.Minute
	// formats are the only formats asked of KLIPY: the files served, and gif in case a GIF has no webp.
	formats = "webp,jpg,gif"
	// apiTimeout bounds an API call; a media file's whole stream gets mediaTimeout.
	apiTimeout   = 10 * time.Second
	mediaTimeout = time.Minute
)

// mediaHost is KLIPY's media hosts: static.klipy.com, static1.klipy.com…
var mediaHost = regexp.MustCompile(`^static[0-9]*\.klipy\.com$`)

// mediaTypes are the types a GIF file may have: it is served from kipitchat's own origin, so never anything a
// browser would run.
var mediaTypes = map[string]bool{"image/webp": true, "image/gif": true, "image/jpeg": true}

// Client is KLIPY's API with the app key, remembering the media URLs of the GIFs it saw last.
type Client struct {
	key  string
	base *url.URL
	// media says whether a media URL may be fetched.
	media func(*url.URL) bool
	http  *http.Client

	known *cache
	// now is time.Now, for tests.
	now func() time.Time

	// lookups are the slugs being asked of KLIPY: a second Media of one waits for the first's answer.
	mu      sync.Mutex
	lookups map[string]*lookup
}

// lookup is a slug being asked of KLIPY; done closes once err is set.
type lookup struct {
	done chan struct{}
	err  error
}

var _ domain.GIFProvider = (*Client)(nil)

// New is KLIPY's API at base (DefaultURL when ""), with key. Media come only from KLIPY's hosts over https; with
// another base (a fake KLIPY, in tests), only from that base's own scheme and host.
func New(key, base string) (*Client, error) {
	base = strings.TrimRight(base, "/")
	if base == "" {
		base = DefaultURL
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, fmt.Errorf("klipy: %q isn't an http(s) URL", base)
	}
	c := &Client{key: key, base: u, known: newCache(MaxKnown), now: time.Now, lookups: map[string]*lookup{}}
	c.media = func(m *url.URL) bool { return m.Scheme == "https" && mediaHost.MatchString(m.Host) }
	if base != DefaultURL {
		c.media = func(m *url.URL) bool { return m.Scheme == u.Scheme && m.Host == u.Host }
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.TLSHandshakeTimeout = 10 * time.Second
	t.ResponseHeaderTimeout = 10 * time.Second
	t.MaxIdleConnsPerHost = 32 // as many as stream at once (gifs.MaxStreams): reused, not redialled
	if base == DefaultURL {
		// shortcut: an HTTPS_PROXY inside the network would be refused too; skip public then if one is ever needed.
		t.DialContext = (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second, Control: public}).DialContext
	}
	c.http = &http.Client{Transport: t, Timeout: mediaTimeout, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		api := r.URL.Scheme == u.Scheme && r.URL.Host == u.Host
		if len(via) < 3 && (api || c.media(r.URL)) {
			return nil
		}
		return errors.New("klipy: redirect refused")
	}}
	return c, nil
}

// cgnat is the shared address space (RFC 6598) carriers and tailnets use.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// public refuses to dial an address that isn't public: KLIPY's hosts resolving inside (private, loopback,
// link-local, CGNAT…) can't take the proxy into kipitchat's own network, whatever the URL checks let through.
func public(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if a := ap.Addr().Unmap(); !a.IsGlobalUnicast() || a.IsPrivate() || cgnat.Contains(a) {
		return fmt.Errorf("klipy: %s isn't a public address", a)
	}
	return nil
}

// rendition is one file of a GIF.
type rendition struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// item is a GIF as KLIPY answers it: of its files by size (hd, md, sm, xs) and format, the two sizes served.
type item struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	File  struct {
		MD map[string]rendition `json:"md"`
		SM map[string]rendition `json:"sm"`
	} `json:"file"`
}

// file is the rendition of one of the GIF files (domain.GIFFile), the animated one as webp or else gif.
func (it item) file(name string) (rendition, bool) {
	size, format, _ := strings.Cut(name, ".")
	files := it.File.MD
	if size == "sm" {
		files = it.File.SM
	}
	formats := []string{format}
	if format == "webp" {
		formats = append(formats, "gif")
	}
	for _, f := range formats {
		if r, ok := files[f]; ok && r.URL != "" {
			return r, true
		}
	}
	return rendition{}, false
}

// gif is it as a message holds it, at the size a message shows; ok is false when it has no file of that size.
func (it item) gif() (g domain.GIF, ok bool) {
	r, ok := it.file(domain.GIFMedium)
	return domain.GIF{Slug: it.Slug, Width: r.Width, Height: r.Height, Title: it.Title}, ok && r.Width > 0 && r.Height > 0
}

// remember keeps the URLs of the files Media serves of items, which it serves from without asking KLIPY again.
func (c *Client) remember(items []item) {
	for _, it := range items {
		if it.Slug == "" {
			continue
		}
		k := known{slug: it.Slug}
		for i, f := range gifFiles {
			r, _ := it.file(f)
			k.urls[i] = r.URL
		}
		c.known.put(k)
	}
}

// get calls the API at path under the key, and returns the GIFs it answers, all of them in KLIPY's order: KLIPY's terms
// forbid filtering or reordering its results.
func (c *Client) get(ctx context.Context, path string, q url.Values) ([]item, error) {
	ctx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()
	u := *c.base
	u.Path += "/api/v1/" + url.PathEscape(c.key) + path
	q.Set("format_filter", formats)
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, c.redact(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("klipy: %s answered %d", path, res.StatusCode)
	}
	var out struct {
		Data struct {
			Data []item `json:"data"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxAPI)).Decode(&out); err != nil {
		return nil, fmt.Errorf("klipy: %s: %w", path, c.redact(err))
	}
	c.remember(out.Data.Data)
	return out.Data.Data, nil
}

// redact keeps the key, which is in the URL's path, out of an error's text.
func (c *Client) redact(err error) error {
	if ue, ok := errors.AsType[*url.Error](err); ok {
		ue.URL = c.base.Host
	}
	return err
}

func (c *Client) Search(ctx context.Context, q string, page int) ([]domain.GIF, error) {
	path, v := "/gifs/trending", url.Values{}
	if q != "" {
		path = "/gifs/search"
		v.Set("q", q)
	}
	v.Set("page", strconv.Itoa(page))
	v.Set("per_page", strconv.Itoa(PerPage))
	items, err := c.get(ctx, path, v)
	out := make([]domain.GIF, 0, len(items))
	for _, it := range items {
		g, _ := it.gif()
		out = append(out, g)
	}
	return out, err
}

func (c *Client) GIF(ctx context.Context, slug string) (domain.GIF, error) {
	it, err := c.item(ctx, slug)
	if err != nil {
		return domain.GIF{}, err
	}
	g, ok := it.gif()
	if !ok { // nothing a message could show
		return domain.GIF{}, domain.ErrNotFound
	}
	return g, nil
}

// item is the GIF slug names, asked of KLIPY.
func (c *Client) item(ctx context.Context, slug string) (item, error) {
	items, err := c.get(ctx, "/gifs/items", url.Values{"slugs": {slug}})
	if err != nil {
		return item{}, err
	}
	for _, it := range items {
		if it.Slug == slug {
			return it, nil
		}
	}
	return item{}, domain.ErrNotFound
}

// lookup is the GIF slug names, kept or asked of KLIPY: once at a time for a slug, however many want it (a channel
// opening on a forgotten GIF), and not again for a minute when KLIPY hasn't it.
func (c *Client) lookup(ctx context.Context, slug string) (known, error) {
	if k, ok, err := c.kept(slug); ok {
		return k, err
	}
	c.mu.Lock()
	l, asking := c.lookups[slug]
	if !asking {
		// A lookup may have ended since the check above: it keeps its answer before it stops being asked.
		if k, ok, err := c.kept(slug); ok {
			c.mu.Unlock()
			return k, err
		}
		l = &lookup{done: make(chan struct{})}
		c.lookups[slug] = l
	}
	c.mu.Unlock()
	if !asking {
		// on its own context: those waiting on it shouldn't fail because the first went away
		_, l.err = c.item(context.WithoutCancel(ctx), slug) // remembers it
		if domain.IsKind(l.err, domain.ErrNotFound) {
			c.known.put(known{slug: slug, missing: c.now().Add(missingFor)})
		}
		c.mu.Lock()
		delete(c.lookups, slug)
		c.mu.Unlock()
		close(l.done)
	}
	select {
	case <-l.done:
	case <-ctx.Done():
		return known{}, ctx.Err()
	}
	if l.err != nil {
		return known{}, l.err
	}
	if k, ok := c.known.get(slug); ok && k.missing.IsZero() {
		return k, nil
	}
	return known{}, domain.ErrNotFound
}

// kept is what the cache says of slug: ok is false when KLIPY must be asked.
func (c *Client) kept(slug string) (k known, ok bool, err error) {
	k, ok = c.known.get(slug)
	switch {
	case ok && k.missing.IsZero():
		return k, true, nil
	case ok && c.now().Before(k.missing):
		return known{}, true, domain.ErrNotFound
	}
	return known{}, false, nil
}

func (c *Client) Media(ctx context.Context, slug, file string) (domain.GIFMedia, error) {
	i := fileIndex(file)
	if i < 0 {
		return domain.GIFMedia{}, domain.ErrNotFound
	}
	k, err := c.lookup(ctx, slug)
	if err != nil {
		return domain.GIFMedia{}, err
	}
	if k.urls[i] == "" {
		return domain.GIFMedia{}, domain.ErrNotFound
	}
	u, err := url.Parse(k.urls[i])
	if err != nil || !c.media(u) {
		return domain.GIFMedia{}, fmt.Errorf("klipy: media of %s off KLIPY's hosts", slug)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return domain.GIFMedia{}, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return domain.GIFMedia{}, c.redact(err)
	}
	typ, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	switch {
	case res.StatusCode == http.StatusNotFound:
		err = domain.ErrNotFound
	case res.StatusCode != http.StatusOK:
		err = fmt.Errorf("klipy: media of %s answered %d", slug, res.StatusCode)
	case !mediaTypes[typ]:
		err = fmt.Errorf("klipy: media of %s is %q", slug, typ)
	case res.ContentLength > MaxMedia:
		err = fmt.Errorf("%w: media of %s is %d bytes, over %d", domain.ErrNotFound, slug, res.ContentLength, MaxMedia)
	}
	if err != nil {
		res.Body.Close()
		return domain.GIFMedia{}, err
	}
	return domain.GIFMedia{Body: &capped{ReadCloser: res.Body, left: MaxMedia}, Type: typ, Size: res.ContentLength}, nil
}

// errTooBig ends a stream that goes past MaxMedia, though it said it wouldn't (or didn't say).
var errTooBig = errors.New("klipy: media over the size cap")

// capped reads at most left bytes, then fails.
type capped struct {
	io.ReadCloser
	left int64
}

func (c *capped) Read(p []byte) (int, error) {
	if c.left <= 0 {
		return 0, errTooBig
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.ReadCloser.Read(p)
	c.left -= int64(n)
	return n, err
}
