package push

import (
	"net/url"
	"sync"
	"time"
)

// A push service failing breakAfter sends in a row, timeouts included, is skipped for breakFor: a slow one doesn't hold
// every message's workers. Past breakFor, sends try again, and the next failure skips it again.
const (
	breakAfter = 5
	breakFor   = time.Minute
)

type breaker struct {
	mu    sync.Mutex
	hosts map[string]*hostState
}

type hostState struct {
	fails int
	until time.Time
}

func host(endpoint string) string {
	u, _ := url.Parse(endpoint)
	if u == nil {
		return ""
	}
	return u.Host
}

// allow is whether endpoint's push service is tried now.
func (b *breaker) allow(endpoint string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	h := b.hosts[host(endpoint)]
	return h == nil || !time.Now().Before(h.until)
}

// record counts a send to endpoint: a failure towards skipping its push service, a success clears them. It is whether
// the service is skipped from now on.
func (b *breaker) record(endpoint string, failed bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	k := host(endpoint)
	if !failed {
		delete(b.hosts, k)
		return false
	}
	if b.hosts == nil {
		b.hosts = map[string]*hostState{}
	}
	h := b.hosts[k]
	if h == nil {
		h = &hostState{}
		b.hosts[k] = h
	}
	if h.fails++; h.fails < breakAfter || time.Now().Before(h.until) {
		return false
	}
	h.until = time.Now().Add(breakFor)
	return true
}
