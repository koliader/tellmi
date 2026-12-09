package users_service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"

	apperr "github.com/koliader/tellmi-sdk/errors"
	errdb "github.com/koliader/tellmi-sdk/errors/db"
	"github.com/koliader/tellmi-sdk/otel"
	"github.com/koliader/tellmi-sdk/rabbitmq"
	"github.com/koliader/tellmi-users/internal/service/password"
	db_store "github.com/koliader/tellmi-users/internal/store/db/sqlc"
)

func (s *Service) createTokenPair(ctx context.Context, q *db_store.Queries, user db_store.User) (*Tokens, error) {
	accessToken, err := s.tokenMaker.CreateToken(user.ID, user.Role, s.accessTokenDuration)
	if err != nil {
		return nil, apperr.New(apperr.Internal, "error to generate access token: %v", err)
	}

	refreshToken, err := s.tokenMaker.CreateToken(user.ID, user.Role, s.refreshTokenDuration)
	if err != nil {
		return nil, apperr.New(apperr.Internal, "error to generate refresh token: %v", err)
	}

	_, err = q.CreateRefreshToken(ctx, db_store.CreateRefreshTokenParams{
		Token:     refreshToken,
		Username:  user.Username,
		ExpiresAt: time.Now().Add(s.refreshTokenDuration),
	})
	if err != nil {
		return nil, apperr.New(apperr.Internal, "error to save refresh token: %v", err)
	}

	return &Tokens{AccessToken: accessToken, RefreshToken: refreshToken}, nil
}

func (s *Service) Register(ctx context.Context, req RegisterParams) (*Tokens, error) {
	hashPassword, err := password.HashPassword(ctx, req.Password)
	if err != nil {
		return nil, apperr.New(apperr.Internal, "error to hash password: %v", err)
	}

	arg := db_store.CreateUserParams{
		Password: hashPassword,
		Username: req.Username,
	}

	// Email is optional: accounts created before it was collected have none,
	// so an empty value is stored as NULL rather than "".
	if email := req.Email; email != "" {
		arg.Email = stringPtr(email)
	}

	var (
		user   db_store.User
		tokens *Tokens
	)

	err = s.store.ExecTx(ctx, func(q *db_store.Queries) error {
		user, err = q.CreateUser(ctx, arg)
		if err != nil {
			return err
		}

		tokens, err = s.createTokenPair(ctx, q, user)
		if err != nil {
			return err
		}

		msgBody, err := json.Marshal(rabbitmq.UserCreated{ID: user.ID, Username: user.Username})
		if err != nil {
			return err
		}

		_, err = q.InsertOutboxEvent(ctx, db_store.InsertOutboxEventParams{
			AggregateType: aggregateTypeUser,
			AggregateID:   user.ID,
			EventType:     eventTypeCreated,
			Payload:       msgBody,
			TraceContext:  stringPtr(otel.InjectTraceContext(ctx)),
		})
		return err
	})
	if err != nil {
		if errdb.ErrorCode(err) == errdb.UniqueViolation {
			return nil, apperr.New(apperr.AlreadyExists, conflictMessage(err))
		}
		if _, ok := apperr.As(err); ok {
			return nil, err
		}
		return nil, apperr.New(apperr.Internal, "error to create a user: %v", err)
	}

	return tokens, nil
}

func (s *Service) Login(ctx context.Context, username, plainPassword string) (*Tokens, error) {
	user, err := s.store.GetUserByUsername(ctx, username)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperr.AuthError(fmt.Errorf("%v", authError))
		}
		return nil, apperr.New(apperr.Internal, "error to get user: %v", err)
	}

	err = password.CheckPassword(ctx, user.Password, plainPassword)
	if err != nil {
		return nil, apperr.AuthError(fmt.Errorf("%v", authError))
	}

	// A blocked account keeps its password but may not obtain new tokens.
	if user.IsBlocked {
		return nil, apperr.New(
			apperr.PermissionDenied,
			"this account has been blocked",
		)
	}

	// if password.NeedsRehash(user.Password) {
	// 	// Re-hashing costs a full argon2 pass, so run it off the login
	// 	// critical path. The update is idempotent; a concurrent login for the
	// 	// same user may trigger it again harmlessly.
	// 	go func(userID uuid.UUID, plain string) {
	// 		rehashed, err := password.HashPassword(context.Background(), plain)
	// 		if err != nil {
	// 			log.Warn().Err(err).Str("user_id", userID.String()).Msg("failed to re-hash password on login")
	// 			return
	// 		}
	// 		if err := s.store.UpdatePassword(context.Background(), userID, rehashed); err != nil {
	// 			log.Warn().Err(err).Str("user_id", userID.String()).Msg("failed to persist re-hashed password on login")
	// 		}
	// 	}(user.ID, plainPassword)
	// }

	var tokens *Tokens
	err = s.store.ExecTx(ctx, func(q *db_store.Queries) error {
		tokens, err = s.createTokenPair(ctx, q, user)
		return err
	})
	if err != nil {
		if _, ok := apperr.As(err); ok {
			return nil, err
		}
		return nil, apperr.New(apperr.Internal, "error to generate tokens: %v", err)
	}

	return tokens, nil
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (*Tokens, error) {
	refreshPayload, err := s.tokenMaker.VerifyToken(refreshToken)
	if err != nil {
		return nil, apperr.AuthError(fmt.Errorf("invalid refresh token"))
	}

	stored, err := s.store.GetRefreshToken(ctx, refreshToken)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperr.AuthError(fmt.Errorf("refresh token not found"))
		}
		return nil, apperr.New(apperr.Internal, "error to get refresh token: %v", err)
	}

	if time.Now().After(stored.ExpiresAt) {
		// best effort: the token is rejected either way
		if err := s.store.DeleteRefreshToken(ctx, refreshToken); err != nil {
			log.Warn().Err(err).Msg("deleting expired refresh token")
		}
		return nil, apperr.AuthError(fmt.Errorf("refresh token expired"))
	}

	user, err := s.store.GetUserByID(ctx, refreshPayload.ID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperr.AuthError(fmt.Errorf("user not found"))
		}
		return nil, apperr.New(apperr.Internal, "error to get user: %v", err)
	}

	// Blocking revokes the stored refresh tokens, so this only triggers for an
	// account blocked while a request was already in flight.
	if user.IsBlocked {
		return nil, apperr.New(
			apperr.PermissionDenied,
			"this account has been blocked",
		)
	}

	var tokens *Tokens
	err = s.store.ExecTx(ctx, func(q *db_store.Queries) error {
		if err := q.DeleteRefreshToken(ctx, refreshToken); err != nil {
			return err
		}
		tokens, err = s.createTokenPair(ctx, q, user)
		return err
	})
	if err != nil {
		if _, ok := apperr.As(err); ok {
			return nil, err
		}
		return nil, apperr.New(apperr.Internal, "error to refresh tokens: %v", err)
	}

	return tokens, nil
}
