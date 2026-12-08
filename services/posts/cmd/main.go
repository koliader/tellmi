package main

import (
	"context"

	"github.com/rs/zerolog/log"

	posts_server "github.com/koliader/tellmi-posts/internal/app/grpc/posts"
	"github.com/koliader/tellmi-posts/internal/lib/config"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	redisclient "github.com/koliader/tellmi-posts/internal/store/redis"
	"github.com/koliader/tellmi-sdk/app"
	"github.com/koliader/tellmi-sdk/otel"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
)

func main() {
	cfg, err := config.LoadConfig(".")
	if err != nil {
		log.Fatal().Err(err).Msg("cannot load config")
	}

	ctx, otelSDK, stop := app.Start(cfg.Environment, otel.Config{ServiceName: "posts-service"})
	defer stop()

	connPool, err := app.NewPgxPool(ctx, cfg.DBSource)
	if err != nil {
		log.Fatal().Err(err).Msg("cannot connect to db")
	}
	defer connPool.Close()
	store := db.NewStore(connPool)

	redisClient := redisclient.New(ctx, redisclient.Config{Addr: cfg.RedisUrl, Password: "", DB: cfg.RedisDBNumber})
	defer redisClient.Close()

	app.StartHealth(cfg.HealthAddress, connPool.Ping)

	server, err := posts_server.NewServer(cfg, store, redisClient)
	if err != nil {
		log.Fatal().Err(err).Msg("cannot create posts server")
	}

	go func() {
		if err := server.ConsumeUserUpdated(ctx); err != nil && err != context.Canceled {
			log.Error().Err(err).Msg("RabbitMQ update user consumer stopped")
		}
	}()
	go func() {
		if err := server.ConsumeUserCreated(ctx); err != nil && err != context.Canceled {
			log.Error().Err(err).Msg("RabbitMQ user created consumer stopped")
		}
	}()

	grpcServer := app.NewGRPCServer(otelSDK)
	pb.RegisterPostsServer(grpcServer, server)
	if err := app.ServeGRPC(ctx, grpcServer, cfg.ServerAddress); err != nil {
		log.Fatal().Err(err).Msg("cannot start gRPC server")
	}

	log.Info().Msg("shutting down posts service")
	server.CloseRabbitMQ()
}
