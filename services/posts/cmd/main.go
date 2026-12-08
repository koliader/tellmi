package main

import (
	"github.com/rs/zerolog/log"

	"github.com/koliader/tellmi-posts/internal/app"
	"github.com/koliader/tellmi-posts/internal/config"
)

func main() {
	cfg, err := config.Load(".")
	if err != nil {
		log.Fatal().Err(err).Msg("cannot load config")
	}
	if err := app.Run(cfg); err != nil {
		log.Fatal().Err(err).Msg("posts service stopped")
	}
}
