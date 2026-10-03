package errdb

import (
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	ForeignKeyViolation = "23503"
	UniqueViolation     = "23505"
	// A CHECK constraint rejected the row, e.g. a size or length bound.
	//
	// Kept apart from UniqueViolation because the caller's response differs: a
	// duplicate is a conflict with data that already exists and often something
	// to change, while a failed CHECK means the request itself was malformed
	// and is always a bad request.
	CheckViolation      = "23514"
	RedisDeleteKeyError = "error to delete redis key"
	RedisSetKeyError    = "error to set redis key"
)

var ErrRecordNotFound = pgx.ErrNoRows
var ErrCacheMiss = errors.New("cache miss")

var ErrUniqueViolation = &pgconn.PgError{
	Code: UniqueViolation,
}

func ErrorCode(err error) string {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return pgErr.Code
	}
	return ""
}

// ConstraintName returns the constraint a Postgres error violated, or "" when
// err is not a Postgres error.
//
// Needed because a single SQLSTATE covers several different failures. A unique
// violation can mean the row the caller meant to insert is a duplicate, or that
// a generated id collided because the identity sequence is behind the data --
// two problems that need opposite responses, so reporting one as the other sends
// the caller looking in the wrong place.
func ConstraintName(err error) string {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return pgErr.ConstraintName
	}
	return ""
}
