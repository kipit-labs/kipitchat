package limit

import (
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// max tries per window per key, then rate_limited with the seconds to wait.
func TestTake(t *testing.T) {
	l := New(2, time.Minute)
	at := time.Now()
	l.Now = func() time.Time { return at }
	for _, key := range []string{"ana", "ana", "bo"} {
		if err := l.Take(key); err != nil {
			t.Fatalf("%s limited too soon: %v", key, err)
		}
	}
	var ce *domain.Error
	if err := l.Take("ana"); !errors.As(err, &ce) || ce.Code != "rate_limited" || ce.Params["retry_after"] != 61 {
		t.Fatalf("third try: %v", err)
	}
	at = at.Add(time.Minute)
	if err := l.Take("ana"); err != nil {
		t.Fatalf("a minute later: %v", err)
	}
}

// Holding sweep keys, the limiter drops those with no try left in the window before counting a new one.
func TestSweeps(t *testing.T) {
	l := New(1, time.Hour)
	at := time.Now()
	l.Now, l.sweep = func() time.Time { return at }, 2
	_ = l.Take("ana")
	at = at.Add(time.Hour)
	if l.Take("bo") != nil || l.Take("bo") == nil {
		t.Fatal("bo isn't limited")
	}
	_ = l.Take("cy")
	if _, ok := l.tries["ana"]; ok || len(l.tries) != 2 {
		t.Fatalf("tries = %v", l.tries)
	}
}
