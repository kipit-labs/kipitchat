package main

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/webpush"
	"github.com/kipit-labs/kipitidy/demo"
)

// The website's demo: this server built for the browser (make demo), its database in the tab's memory. It answers the
// requests web/src/demo hands it instead of listening. The page's own address and settings are in the environment.

func init() { serveDemo = runDemo }

func runDemo() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.Version = version
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	ctx := context.Background()
	st, err := sqlite.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	// Friends, and so private messages, are kipitid's or those of a server that left it: the demo is one that did.
	if err := st.SetSetting(ctx, "kipitid_left", "demo"); err != nil {
		return err
	}
	app, err := wire(ctx, cfg, st, webpush.Sender{}, log)
	if err != nil {
		return err
	}
	demo.Serve(ctx, app.handler)
	return nil
}

// noVoice stands for the SFU, which a tab can't be: the made-up members show in a voice channel and no sound goes
// anywhere. The app keeps the visitor out (web/src/features/voice/CallProvider.tsx), and no screen may be shared.
type noVoice struct{ domain.SFU }

func openVoice(context.Context, config.Config, *slog.Logger) (domain.SFU, error) {
	return noVoice{}, nil
}

func (noVoice) Join(string, string, string, domain.PeerEvents) error { return nil }
func (noVoice) Mute(string, bool, bool) error                        { return nil }
func (noVoice) Leave(string)                                         {}
func (noVoice) Answer(string, string) error                          { return errors.ErrUnsupported }
func (noVoice) Candidate(string, domain.ICECandidate) error          { return errors.ErrUnsupported }
