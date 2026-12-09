package users_service

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	apperr "github.com/koliader/tellmi-sdk/errors"
	errdb "github.com/koliader/tellmi-sdk/errors/db"
	"github.com/koliader/tellmi-sdk/token"
	db_store "github.com/koliader/tellmi-users/internal/store/db/sqlc"
	"github.com/rs/zerolog/log"
)

func (s *Service) GetUserByID(ctx context.Context, rawID string) (*db_store.User, error) {
	id, err := uuid.Parse(rawID)
	if err != nil {
		return nil, apperr.New(apperr.InvalidArgument, "invalid UUID")
	}
	user, err := s.store.GetUserByID(ctx, id)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperr.AuthError(fmt.Errorf("%v", userNotFound))
		}
		return nil, apperr.New(apperr.Internal, "error to get user: %v", err)
	}
	return &user, nil
}

func (s *Service) ListUsers(ctx context.Context) (*[]db_store.User, error) {
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Internal, "error to list users: %v", err)
	}
	return &users, nil
}

// SetUserBlocked blocks or unblocks an account. Administrators only; the gRPC
// layer authorises the role before reaching here.
//
// Blocking also revokes the account's refresh tokens, so the long-lived
// sessions cannot be renewed and the account is locked out once its current
// access token expires.
func (s *Service) SetUserBlocked(
	ctx context.Context,
	rawID string,
	isBlocked bool,
	payload *token.Payload,
) (*db_store.User, error) {
	id, err := uuid.Parse(rawID)
	if err != nil {
		return nil, apperr.New(apperr.InvalidArgument, "invalid user id")
	}

	// An admin must not be able to lock themselves out of the dashboard.
	if id == payload.ID && isBlocked {
		return nil, apperr.New(
			apperr.InvalidArgument,
			"you cannot block your own account",
		)
	}

	var (
		updatedUser   db_store.User
		revokedTokens int
	)
	err = s.store.ExecTx(ctx, func(q *db_store.Queries) error {
		updated, err := q.SetUserBlocked(ctx, db_store.SetUserBlockedParams{
			ID:        id,
			IsBlocked: isBlocked,
		})
		if err != nil {
			return err
		}
		updatedUser = updated

		if isBlocked {
			affected, err := q.DeleteRefreshTokensByUserId(ctx, id)
			if err != nil {
				return err
			}
			revokedTokens = int(affected)
		}

		return nil
	})
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperr.New(apperr.NotFound, userNotFound)
		}
		if errdb.ErrorCode(err) == errdb.ForeignKeyViolation {
			return nil, apperr.New(apperr.NotFound, userNotFound)
		}
		if _, ok := apperr.As(err); ok {
			return nil, err
		}
		return nil, apperr.New(apperr.Internal, "error to update user: %v", err)
	}

	log.Info().
		Str("user_id", id.String()).
		Bool("is_blocked", isBlocked).
		Int("revoked_sessions", revokedTokens).
		Msg("user blocked state changed")

	return &updatedUser, nil
}
