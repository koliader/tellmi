// Package app wires the gateway together and runs it until the process is
// asked to stop.
package app

import (
	"fmt"

	"github.com/rs/zerolog/log"

	"github.com/koliader/tellmi-gateway/internal/config"
	"github.com/koliader/tellmi-gateway/internal/transport/api"
	"github.com/koliader/tellmi-sdk/app"
	"github.com/koliader/tellmi-sdk/otel"
)

func Run(cfg config.Config) error {
	ctx, _, stop := app.Start(cfg.Environment, otel.Config{ServiceName: "gateway-service", Insecure: true})
	defer stop()

	app.StartHealth(cfg.HealthAddress)

	server, err := api.NewServer(cfg)
	if err != nil {
		return fmt.Errorf("cannot create server: %w", err)
	}
	if err := server.Serve(ctx, cfg.ServerAddress); err != nil {
		return fmt.Errorf("cannot serve: %w", err)
	}
	log.Info().Msg("gateway stopped")
	return nil
}
