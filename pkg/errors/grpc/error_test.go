package errgrpc

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	apperr "github.com/koliader/tellmi-sdk/errors"
)

func TestToStatus(t *testing.T) {
	cases := map[apperr.Code]codes.Code{
		apperr.Internal:           codes.Internal,
		apperr.InvalidArgument:    codes.InvalidArgument,
		apperr.NotFound:           codes.NotFound,
		apperr.AlreadyExists:      codes.AlreadyExists,
		apperr.PermissionDenied:   codes.PermissionDenied,
		apperr.Unauthenticated:    codes.Unauthenticated,
		apperr.FailedPrecondition: codes.FailedPrecondition,
	}
	for code, want := range cases {
		st, ok := status.FromError(ToStatus(apperr.New(code, "msg", errors.New("cause"))))
		require.True(t, ok)
		require.Equal(t, want, st.Code(), code.String())
		require.Equal(t, "msg: cause", st.Message())
	}

	wrapped := fmt.Errorf("context: %w", apperr.New(apperr.NotFound, "gone"))
	st, _ := status.FromError(ToStatus(wrapped))
	require.Equal(t, codes.NotFound, st.Code())
	require.Equal(t, "gone", st.Message())

	plain := errors.New("plain")
	require.Equal(t, plain, ToStatus(plain))
	require.Nil(t, ToStatus(nil))
}
