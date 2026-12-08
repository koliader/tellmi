package api

import (
	"context"

	"github.com/koliader/tellmi-gateway/internal/transport/api/middleware"
	users_client "github.com/koliader/tellmi-sdk/clients/users"
	"github.com/koliader/tellmi-sdk/model"
)

// blockedResolver answers the gateway's "is this caller blocked?" question.
//
// It reuses GetMe, which is already authorised: the users service validates the
// caller's own token and returns that caller's own record, so no new
// unauthenticated RPC is needed just to read a flag.
type blockedResolver struct {
	client *users_client.Client
}

func newBlockedResolver(client *users_client.Client) *blockedResolver {
	return &blockedResolver{client: client}
}

var _ middleware.BlockedChecker = (*blockedResolver)(nil)

func (r *blockedResolver) IsBlocked(
	ctx context.Context,
	accessToken string,
) (bool, error) {
	// The blocked check sits on the hot path, so it gets a much shorter budget
	// than the 60s handler timeout.
	ctx, cancel := context.WithTimeout(ctx, blockedCheckTimeout)
	defer cancel()

	res, code, err := r.client.GetMe(ctx, model.AuthHeaders{Token: accessToken})
	if err != nil {
		// A rejected or expired token is not a blocked account; the auth
		// middleware has already validated the signature.
		if code != nil {
			return false, nil
		}
		return false, err
	}

	return res.User.IsBlocked, nil
}
