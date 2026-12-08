package main

import (
	"time"

	"github.com/rs/zerolog/log"

	"github.com/koliader/tellmi-sdk/app"
	"github.com/koliader/tellmi-sdk/config"
	"github.com/koliader/tellmi-sdk/middleware"
	"github.com/koliader/tellmi-sdk/otel"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
	"github.com/koliader/tellmi-sdk/rabbitmq"
	"github.com/koliader/tellmi-sdk/token"
	users_service "github.com/koliader/tellmi-users/internal/service/users"
	db "github.com/koliader/tellmi-users/internal/store/db/sqlc"
	"github.com/koliader/tellmi-users/internal/transport/dispatcher"
	users_server "github.com/koliader/tellmi-users/internal/transport/grpc"
)

type Config struct {
	DBSource             string        `mapstructure:"DB_SOURCE"`
	ServerAddress        string        `mapstructure:"SERVER_ADDRESS"`
	TokenKey             string        `mapstructure:"TOKEN_KEY"`
	AccessTokenDuration  time.Duration `mapstructure:"ACCESS_TOKEN_DURATION"`
	RefreshTokenDuration time.Duration `mapstructure:"REFRESH_TOKEN_DURATION"`
	Environment          string        `mapstructure:"ENVIRONMENT"`
	RbmUrl               string        `mapstructure:"RBM_URL"`
	HealthAddress        string        `mapstructure:"HEALTH_ADDRESS" config:"optional"`
}

func main() {
	var cfg Config
	if err := config.Load(".", &cfg); err != nil {
		log.Fatal().Err(err).Msg("cannot load config")
	}

	ctx, otelSDK, stop := app.Start(cfg.Environment, otel.Config{ServiceName: "users-service"})
	defer stop()

	connPool, err := app.NewPgxPool(ctx, cfg.DBSource)
	if err != nil {
		log.Fatal().Err(err).Msg("cannot connect to db")
	}
	defer connPool.Close()
	store := db.NewStore(connPool)

	app.StartHealth(cfg.HealthAddress, connPool.Ping)

	tokenMaker, err := token.NewJWTMaker(cfg.TokenKey)
	if err != nil {
		log.Fatal().Err(err).Msg("cannot create token maker")
	}

	rabbitmqClient, err := rabbitmq.NewClient(cfg.RbmUrl)
	if err != nil {
		log.Fatal().Err(err).Msg("cannot create rabbitmq client")
	}
	defer rabbitmqClient.Close()

	svc, err := users_service.NewService(tokenMaker, cfg.AccessTokenDuration, cfg.RefreshTokenDuration, store)
	if err != nil {
		log.Fatal().Err(err).Msg("cannot create users service")
	}

	outboxDispatcher := dispatcher.New(store, rabbitmqClient, dispatcher.Config{
		MeterProvider: otelSDK.MeterProvider,
	})
	outboxDispatcher.Start(ctx)

	grpcServer := app.NewGRPCServer(otelSDK)
	pb.RegisterUsersServer(grpcServer, users_server.NewServer(svc, middleware.NewMiddleware(tokenMaker)))

	if err := app.ServeGRPC(ctx, grpcServer, cfg.ServerAddress); err != nil {
		log.Fatal().Err(err).Msg("cannot start gRPC server")
	}
}
