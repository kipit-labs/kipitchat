package main

import (
	"context"
	"log/slog"
	"time"
)

// issuerWait is how long the app waits at start for an issuer it can't reach, such as kipitid deployed alongside,
// its certificate not ready yet, before failing.
const issuerWait = 2 * time.Minute

// waitForIssuer asks probe whether the issuer is kipitid until it answers, waiting longer each time (sleep), and
// gives its last error after issuerWait: the app never starts without knowing.
func waitForIssuer(ctx context.Context, probe func(context.Context) (bool, error), sleep func(context.Context, time.Duration) error,
	log *slog.Logger) (bool, error) {
	var waited time.Duration
	for d := time.Second; ; d = min(2*d, 30*time.Second) {
		ok, err := probe(ctx)
		if err == nil || waited >= issuerWait {
			return ok, err
		}
		d = min(d, issuerWait-waited)
		log.Warn("waiting for the sign-in provider", "in", d, "err", err)
		if err := sleep(ctx, d); err != nil {
			return false, err
		}
		waited += d
	}
}

// sleep waits d, or less if ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
