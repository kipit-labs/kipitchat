package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

// sleeps records the waits instead of sleeping.
type sleeps []time.Duration

func (s *sleeps) sleep(_ context.Context, d time.Duration) error {
	*s = append(*s, d)
	return nil
}

func (s sleeps) total() (t time.Duration) {
	for _, d := range s {
		t += d
	}
	return t
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// kipitid starting alongside, its certificate not ready yet: the app waits for it, longer each time.
func TestWaitForIssuerReachedLater(t *testing.T) {
	t.Parallel()
	tries := 0
	probe := func(context.Context) (bool, error) {
		if tries++; tries < 4 {
			return false, errors.New("x509: certificate signed by unknown authority")
		}
		return true, nil
	}
	var s sleeps
	ok, err := waitForIssuer(t.Context(), probe, s.sleep, quiet)
	if err != nil || !ok || tries != 4 {
		t.Fatalf("= %v, %v after %d tries", ok, err, tries)
	}
	if len(s) != 3 || s[0] >= s[1] || s[1] >= s[2] {
		t.Errorf("waits = %v", s)
	}
}

// An issuer that never answers fails the start after about 2 minutes, as an unreachable one always did.
func TestWaitForIssuerNeverReached(t *testing.T) {
	t.Parallel()
	down := errors.New("connection refused")
	var s sleeps
	ok, err := waitForIssuer(t.Context(), func(context.Context) (bool, error) { return false, down }, s.sleep, quiet)
	if ok || !errors.Is(err, down) {
		t.Fatalf("= %v, %v", ok, err)
	}
	if total := s.total(); total < 110*time.Second || total > 130*time.Second {
		t.Errorf("waited %v: %v", total, s)
	}
}

// An issuer that answers isn't asked again, whether it is kipitid or not; a start given up stops waiting.
func TestWaitForIssuerAnswers(t *testing.T) {
	t.Parallel()
	var s sleeps
	if ok, err := waitForIssuer(t.Context(), func(context.Context) (bool, error) { return false, nil }, s.sleep, quiet); ok || err != nil || len(s) != 0 {
		t.Errorf("not kipitid = %v, %v, waits %v", ok, err, s)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	stop := func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	if _, err := waitForIssuer(ctx, func(context.Context) (bool, error) { return false, errors.New("down") }, stop, quiet); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled = %v", err)
	}
	if err := sleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("sleep, canceled = %v", err)
	}
}
