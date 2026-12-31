//go:build !js

package main

import (
	"context"
	"log/slog"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sfu"
)

// openVoice listens on the voice port until ctx ends.
func openVoice(ctx context.Context, cfg config.Config, log *slog.Logger) (domain.SFU, error) {
	room, err := sfu.New(sfu.Config{Port: cfg.VoicePort, PublicIP: cfg.PublicIP, ScreenKbps: cfg.ScreenKbps, Log: log})
	if err != nil {
		return nil, err
	}
	go func() {
		<-ctx.Done()
		_ = room.Close()
	}()
	udp, tcp := room.Ports()
	log.Info("voice listening", "udp", udp, "tcp", tcp, "public_ip", cfg.PublicIP)
	return room, nil
}
