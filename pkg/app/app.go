// Package app holds the startup and shutdown plumbing every service shares, so
// a service's main only wires its own dependencies.
package app

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"github.com/koliader/tellmi-sdk/health"
	"github.com/koliader/tellmi-sdk/middleware"
	"github.com/koliader/tellmi-sdk/otel"
)

// Start sets up logging, a context cancelled on SIGINT or SIGTERM, and
// OpenTelemetry. The returned stop function flushes telemetry and releases the
// signal handler; defer it in main.
func Start(environment string, otelCfg otel.Config) (context.Context, *otel.SDK, func()) {
	if environment == "dev" {
		log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr}).Hook(otel.NewZerologHook())
	} else {
		log.Logger = log.Logger.Hook(otel.NewZerologHook())
	}
	zerolog.DefaultContextLogger = &log.Logger

	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	sdk, err := otel.Init(ctx, otelCfg)
	if err != nil {
		log.Fatal().Err(err).Msg("cannot init otel")
	}

	stop := func() {
		if err := sdk.Shutdown(context.Background()); err != nil {
			log.Error().Err(err).Msg("otel shutdown")
		}
		stopSignals()
	}
	return ctx, sdk, stop
}

// StartHealth serves /healthz (running checks) and /metrics in the background.
// An empty address disables it.
func StartHealth(addr string, checks ...health.Check) {
	if addr == "" {
		return
	}
	server := health.NewServer(addr, checks...).WithHandler("/metrics", otel.MetricsHandler())
	go func() {
		log.Info().Msgf("start health server at %s", addr)
		if err := server.Start(); err != nil {
			log.Error().Err(err).Msg("health server stopped")
		}
	}()
}

// NewPgxPool connects to Postgres with query tracing.
func NewPgxPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pgxConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse db config: %w", err)
	}
	pgxConfig.ConnConfig.Tracer = otelpgx.NewTracer()
	pool, err := pgxpool.NewWithConfig(ctx, pgxConfig)
	if err != nil {
		return nil, fmt.Errorf("connect to db: %w", err)
	}
	return pool, nil
}

// NewGRPCServer returns a server with request logging and OpenTelemetry
// instrumentation. Register services on it, then call ServeGRPC.
func NewGRPCServer(sdk *otel.SDK) *grpc.Server {
	return grpc.NewServer(
		// The logger runs outside the error mapping, so it logs the status the
		// client receives.
		grpc.ChainUnaryInterceptor(middleware.GrpcLogger, middleware.GrpcErrors),
		grpc.StatsHandler(otelgrpc.NewServerHandler(
			otelgrpc.WithTracerProvider(sdk.TracerProvider),
			otelgrpc.WithMeterProvider(sdk.MeterProvider),
		)),
	)
}

// ServeGRPC listens on addr and serves until ctx is cancelled, then stops
// gracefully, letting in-flight calls finish. It returns nil after a graceful
// stop and an error if the server could not start.
func ServeGRPC(ctx context.Context, server *grpc.Server, addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}
	reflection.Register(server)

	go func() {
		<-ctx.Done()
		server.GracefulStop()
	}()

	log.Info().Msgf("start gRPC server at %s", listener.Addr().String())
	return server.Serve(listener)
}
