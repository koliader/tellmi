// Package app wires the users service together and runs it until the
// process is asked to stop.
package app

import (
	"fmt"

	"github.com/koliader/tellmi-sdk/app"
	"github.com/koliader/tellmi-sdk/middleware"
	"github.com/koliader/tellmi-sdk/otel"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
	"github.com/koliader/tellmi-sdk/rabbitmq"
	"github.com/koliader/tellmi-sdk/token"
	"github.com/rs/zerolog/log"

	"github.com/koliader/tellmi-users/internal/config"
	users_service "github.com/koliader/tellmi-users/internal/service/users"
	db "github.com/koliader/tellmi-users/internal/store/db/sqlc"
	"github.com/koliader/tellmi-users/internal/transport/dispatcher"
	users_server "github.com/koliader/tellmi-users/internal/transport/grpc"
)

func Run(cfg config.Config) error {
	ctx, otelSDK, stop := app.Start(cfg.Environment, otel.Config{ServiceName: "users-service"})
	defer stop()

	connPool, err := app.NewPgxPool(ctx, cfg.DBSource)
	if err != nil {
		return fmt.Errorf("cannot connect to db: %w", err)
	}
	defer connPool.Close()
	store := db.NewStore(connPool)

	app.StartHealth(cfg.HealthAddress, connPool.Ping)

	tokenMaker, err := token.NewJWTMaker(cfg.TokenKey)
	if err != nil {
		return fmt.Errorf("cannot create token maker: %w", err)
	}

	rabbitmqClient, err := rabbitmq.NewClient(cfg.RbmURL)
	if err != nil {
		return fmt.Errorf("cannot create rabbitmq client: %w", err)
	}
	defer func() {
		if err := rabbitmqClient.Close(); err != nil {
			log.Warn().Err(err).Msg("closing rabbitmq client")
		}
	}()

	svc, err := users_service.NewService(tokenMaker, cfg.AccessTokenDuration, cfg.RefreshTokenDuration, store)
	if err != nil {
		return fmt.Errorf("cannot create users service: %w", err)
	}

	outboxDispatcher := dispatcher.New(store, rabbitmqClient, dispatcher.Config{
		MeterProvider: otelSDK.MeterProvider,
	})
	outboxDispatcher.Start(ctx)

	grpcServer := app.NewGRPCServer(otelSDK)
	pb.RegisterUsersServer(grpcServer, users_server.NewServer(svc, middleware.NewMiddleware(tokenMaker)))

	if err := app.ServeGRPC(ctx, grpcServer, cfg.ServerAddress); err != nil {
		return fmt.Errorf("cannot start gRPC server: %w", err)
	}
	return nil
}
