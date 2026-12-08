package errgrpc

import (
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	apperr "github.com/koliader/tellmi-sdk/errors"
)

var toGRPC = map[apperr.Code]codes.Code{
	apperr.Internal:           codes.Internal,
	apperr.InvalidArgument:    codes.InvalidArgument,
	apperr.NotFound:           codes.NotFound,
	apperr.AlreadyExists:      codes.AlreadyExists,
	apperr.PermissionDenied:   codes.PermissionDenied,
	apperr.Unauthenticated:    codes.Unauthenticated,
	apperr.FailedPrecondition: codes.FailedPrecondition,
}

// ToStatus turns an *apperr.Error into the gRPC status carrying its code and
// message. Any other error is returned unchanged, for gRPC to report as it
// does by default.
func ToStatus(err error) error {
	e, ok := apperr.As(err)
	if !ok {
		return err
	}
	code, known := toGRPC[e.Code]
	if !known {
		code = codes.Internal
	}
	return status.Error(code, e.Message)
}

func GetErrorCode(err error) *codes.Code {
	grpcStatus, _ := status.FromError(err)
	grpcCode := grpcStatus.Code()
	return &grpcCode
}

func ErrorResponse(err error) error {
	return errors.New(status.Convert(err).Message())
}
