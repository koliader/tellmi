package apperr

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	cause := errors.New("boom")

	e := New(NotFound, "user not found")
	require.Equal(t, "user not found", e.Error())
	require.Nil(t, e.Unwrap())

	e = New(Internal, "error to get user", cause)
	require.Equal(t, "error to get user: boom", e.Error())
	require.ErrorIs(t, e, cause)

	// A verb in the message is not formatted, matching the messages clients
	// have always received.
	e = New(Unauthenticated, "error to authorize admin: %v", cause)
	require.Equal(t, "error to authorize admin: %v: boom", e.Error())
}

func TestCodeOf(t *testing.T) {
	require.Equal(t, NotFound, CodeOf(New(NotFound, "x")))
	require.Equal(t, NotFound, CodeOf(fmt.Errorf("wrapped: %w", New(NotFound, "x"))))
	require.Equal(t, Internal, CodeOf(errors.New("plain")))
	require.Equal(t, Unauthenticated, CodeOf(AuthError(errors.New("bad token"))))
	require.Equal(t, "authentication error: bad token", AuthError(errors.New("bad token")).Error())
}
