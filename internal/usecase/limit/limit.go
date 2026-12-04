// Package limit holds the use cases' rate limits: tries per key (a user, a user in a channel) in a sliding window,
// counted in memory, since they mean nothing after a restart.
package limit

import (
	"sync"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// ErrRateLimited is a try past the limit; Take fills in retry_after, in seconds.
var ErrRateLimited = domain.Coded(domain.ErrLimited, "rate_limited", "too many tries: wait a little")

// Limiter lets each key try max times per window.
type Limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	// Now is time.Now, for tests.
	Now   func() time.Time
	tries map[string][]time.Time
	sweep int // past this many keys, a new one first drops the keys with no try in the window
}

func New(maxTries int, window time.Duration) *Limiter {
	return &Limiter{max: maxTries, window: window, Now: time.Now, tries: map[string][]time.Time{}, sweep: 10_000}
}

// Take counts a try of key's, or answers ErrRateLimited with how long until key may try again.
func (l *Limiter) Take(key string) error {
	if wait := l.take(key); wait > 0 {
		e := *ErrRateLimited
		e.Params = map[string]any{"retry_after": int(wait.Seconds()) + 1}
		return &e
	}
	return nil
}

func (l *Limiter) take(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.Now()
	if _, ok := l.tries[key]; !ok && len(l.tries) >= l.sweep {
		for k, ts := range l.tries { // a key's tries otherwise only go when it comes back
			if now.Sub(ts[len(ts)-1]) >= l.window {
				delete(l.tries, k)
			}
		}
	}
	recent := l.tries[key][:0]
	for _, t := range l.tries[key] {
		if now.Sub(t) < l.window {
			recent = append(recent, t)
		}
	}
	if len(recent) >= l.max {
		l.tries[key] = recent
		return recent[0].Add(l.window).Sub(now)
	}
	l.tries[key] = append(recent, now)
	return 0
}
