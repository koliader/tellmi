package middleware

import (
	"context"
	"time"

	"github.com/rs/zerolog/log"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	errgrpc "github.com/koliader/tellmi-sdk/errors/grpc"
)

// GrpcLogger logs every unary call with its method, status and duration.
func GrpcLogger(
	ctx context.Context,
	req any,
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (resp any, err error) {
	startTime := time.Now()
	res, err := handler(ctx, req)
	duration := time.Since(startTime)
	statusCode := codes.Unknown
	if st, ok := status.FromError(err); ok {
		statusCode = st.Code()
	}
	logger := log.Info()
	if err != nil {
		logger = log.Error().Err(err)
	}
	logger.Str("protocol", "grpc").
		Str("method", info.FullMethod).
		Int("status_code", int(statusCode)).
		Str("status_text", statusCode.String()).
		Dur("duration", duration).
		Msg("received a gRPC req")
	return res, err
}

// GrpcErrors turns the *apperr.Error a handler returns into the gRPC status
// its code maps to. It is the one place a service's errors become gRPC
// errors, so business code never builds a status itself.
func GrpcErrors(
	ctx context.Context,
	req any,
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (any, error) {
	res, err := handler(ctx, req)
	if err != nil {
		return res, errgrpc.ToStatus(err)
	}
	return res, nil
}
