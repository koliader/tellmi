package main

import (
	"github.com/rs/zerolog/log"

	"github.com/koliader/tellmi-gateway/internal/config"
	"github.com/koliader/tellmi-gateway/internal/transport/api"
	"github.com/koliader/tellmi-sdk/app"
	"github.com/koliader/tellmi-sdk/otel"
)

func main() {
	cfg, err := config.LoadConfig(".")
	if err != nil {
		log.Fatal().Err(err).Msg("cannot load config")
	}

	_, _, stop := app.Start(cfg.Environment, otel.Config{ServiceName: "gateway-service", Insecure: true})
	defer stop()

	app.StartHealth(cfg.HealthAddress)

	server, err := api.NewServer(cfg)
	if err != nil {
		log.Fatal().Err(err).Msg("cannot create server")
	}
	if err := server.Start(cfg.ServerAddress); err != nil {
		log.Fatal().Err(err).Msg("cannot start server")
	}
}
