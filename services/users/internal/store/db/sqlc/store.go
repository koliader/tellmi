package db

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store interface {
	CreateUser(ctx context.Context, arg CreateUserParams) (User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (User, error)
	GetUserByUsername(ctx context.Context, username string) (User, error)
	GetUserByEmail(ctx context.Context, email string) (User, error)
	ListUsers(ctx context.Context) ([]User, error)
	UpdateUserProfile(ctx context.Context, arg UpdateUserProfileParams) (User, error)
	GetUserAvatar(ctx context.Context, id uuid.UUID) (GetUserAvatarRow, error)
	SetUserAvatar(ctx context.Context, arg SetUserAvatarParams) (User, error)
	RemoveUserAvatar(ctx context.Context, id uuid.UUID) (User, error)
	SetUserBlocked(ctx context.Context, arg SetUserBlockedParams) (User, error)
	IsUserBlocked(ctx context.Context, id uuid.UUID) (bool, error)
	UpdatePassword(ctx context.Context, id uuid.UUID, password string) error
	CreateRefreshToken(ctx context.Context, arg CreateRefreshTokenParams) (RefreshToken, error)
	GetRefreshToken(ctx context.Context, token string) (RefreshToken, error)
	DeleteRefreshToken(ctx context.Context, token string) error
	DeleteRefreshTokensByUsername(ctx context.Context, username string) error
	DeleteRefreshTokensByUserId(ctx context.Context, id uuid.UUID) (int64, error)

	InsertOutboxEvent(ctx context.Context, arg InsertOutboxEventParams) (OutboxEvent, error)
	GetOutboxEventById(ctx context.Context, id uuid.UUID) (OutboxEvent, error)
	ListUnpublishedOutboxEvents(ctx context.Context, limit int32) ([]OutboxEvent, error)
	CountUnpublishedOutboxEvents(ctx context.Context) (int64, error)
	MarkOutboxEventPublished(ctx context.Context, id uuid.UUID) error
	DeletePublishedOutboxEvents(ctx context.Context, interval pgtype.Interval) error

	ExecTx(ctx context.Context, fn func(q *Queries) error) error
}

type SQLStore struct {
	connPool *pgxpool.Pool
	*Queries
}

func NewStore(connPool *pgxpool.Pool) Store {
	return &SQLStore{
		connPool: connPool,
		Queries:  New(connPool),
	}
}

func (s *SQLStore) UpdatePassword(ctx context.Context, id uuid.UUID, password string) error {
	_, err := s.connPool.Exec(ctx, "UPDATE users SET password = $2 WHERE id = $1", id, password)
	return err
}

func (s *SQLStore) ExecTx(ctx context.Context, fn func(q *Queries) error) error {
	tx, err := s.connPool.Begin(ctx)
	if err != nil {
		return err
	}

	defer func() {
		if r := recover(); r != nil {
			_ = tx.Rollback(ctx) // re-panicking; the rollback outcome cannot be reported
			panic(r)
		}
	}()

	err = fn(s.WithTx(tx))
	if err != nil {
		rollbackErr := tx.Rollback(ctx)
		if rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			return errors.Join(err, rollbackErr)
		}
		return err
	}

	return tx.Commit(ctx)
}
