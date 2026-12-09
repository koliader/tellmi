// Package app wires the posts service together and runs it until the
// process is asked to stop.
package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/rs/zerolog/log"

	"github.com/koliader/tellmi-posts/internal/config"
	categories_service "github.com/koliader/tellmi-posts/internal/service/categories"
	comments_service "github.com/koliader/tellmi-posts/internal/service/comments"
	posts_service "github.com/koliader/tellmi-posts/internal/service/posts"
	users_service "github.com/koliader/tellmi-posts/internal/service/users"
	"github.com/koliader/tellmi-posts/internal/store/cache"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	redisclient "github.com/koliader/tellmi-posts/internal/store/redis"
	posts_server "github.com/koliader/tellmi-posts/internal/transport/grpc"
	localrabbitmq "github.com/koliader/tellmi-posts/internal/transport/rabbitmq"
	"github.com/koliader/tellmi-sdk/app"
	"github.com/koliader/tellmi-sdk/middleware"
	"github.com/koliader/tellmi-sdk/otel"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
	"github.com/koliader/tellmi-sdk/rabbitmq"
	"github.com/koliader/tellmi-sdk/token"
)

func Run(cfg config.Config) error {
	ctx, otelSDK, stop := app.Start(cfg.Environment, otel.Config{ServiceName: "posts-service"})
	defer stop()

	connPool, err := app.NewPgxPool(ctx, cfg.DBSource)
	if err != nil {
		return fmt.Errorf("cannot connect to db: %w", err)
	}
	defer connPool.Close()
	store := db.NewStore(connPool)

	redisClient := redisclient.New(ctx, redisclient.Config{Addr: cfg.RedisURL, Password: "", DB: cfg.RedisDBNumber})
	defer func() {
		if err := redisClient.Close(); err != nil {
			log.Warn().Err(err).Msg("closing redis client")
		}
	}()

	app.StartHealth(cfg.HealthAddress, connPool.Ping)

	tokenMaker, err := token.NewJWTMaker(cfg.TokenKey)
	if err != nil {
		return fmt.Errorf("cannot create token maker: %w", err)
	}

	rabbitmqClient, err := rabbitmq.NewClient(cfg.RbmURL)
	if err != nil {
		return fmt.Errorf("cannot create rabbitmq client: %w", err)
	}

	// One cache instance shared by every service, so a change made through any
	// of them invalidates the same cached posts.
	postsCache := cache.NewPostsCache(redisClient)
	postsService := posts_service.NewService(&store, postsCache)
	categoriesService := categories_service.NewService(&store, postsCache)
	commentsService := comments_service.NewService(&store, postsCache)
	usersService := users_service.NewService(&store, postsCache)

	consumer := localrabbitmq.NewConsumer(rabbitmqClient, usersService)
	go func() {
		if err := consumer.ConsumeUserUpdated(ctx); err != nil && !errors.Is(err, context.Canceled) {
			log.Error().Err(err).Msg("RabbitMQ update user consumer stopped")
		}
	}()
	go func() {
		if err := consumer.ConsumeUserCreated(ctx); err != nil && !errors.Is(err, context.Canceled) {
			log.Error().Err(err).Msg("RabbitMQ user created consumer stopped")
		}
	}()

	grpcServer := app.NewGRPCServer(otelSDK)
	pb.RegisterPostsServer(grpcServer, posts_server.NewServer(
		postsService, categoriesService, commentsService, middleware.NewMiddleware(tokenMaker),
	))
	serveErr := app.ServeGRPC(ctx, grpcServer, cfg.ServerAddress)

	// After the gRPC server has drained, so no in-flight request loses its
	// connection, and before the consumers' context is gone for good.
	log.Info().Msg("shutting down posts service")
	if err := rabbitmqClient.Close(); err != nil {
		log.Error().Err(err).Msg("error closing rabbitmq client")
	}
	if serveErr != nil {
		return fmt.Errorf("cannot start gRPC server: %w", serveErr)
	}
	return nil
}
