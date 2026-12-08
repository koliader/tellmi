package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	connPool *pgxpool.Pool
	*Queries
}

func NewStore(connPool *pgxpool.Pool) Store {
	return Store{connPool: connPool, Queries: New(connPool)}
}

// WithTx runs fn inside a transaction, committing when it returns nil and
// rolling back on error or panic. Needed wherever two statements must not be
// observable apart -- notably deleting a category, which has to move that
// category's posts to the fallback before the row disappears.
//
// A rollback is still attempted after a successful commit, where it is a no-op,
// so callers do not need their own defer.
func (s *Store) WithTx(ctx context.Context, fn func(*Queries) error) error {
	tx, err := s.connPool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(s.Queries.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
