package users_service

import (
	"context"

	"github.com/google/uuid"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
)

// Store is the slice of the database the users service uses. It keeps the
// posts service's own copy of each member, fed by events from the users
// service, so posts can be listed with their author without a call across.
type Store interface {
	CreateUser(ctx context.Context, arg db.CreateUserParams) (db.User, error)
	GetUser(ctx context.Context, id uuid.UUID) (db.User, error)
	GetUserByUsername(ctx context.Context, username string) (db.User, error)
	ListPostIdsByUser(ctx context.Context, id uuid.UUID) ([]int64, error)
	UpdateUser(ctx context.Context, arg db.UpdateUserParams) (db.User, error)
}

// PostsCache is the narrow slice of the posts cache this service needs: a
// username change can only ever drop a cached post, never populate or read one.
type PostsCache interface {
	DeleteByID(ctx context.Context, id int64) error
	DeleteFeed(ctx context.Context) error
}

type Service struct {
	store Store
	// postsCache exists to drop cached copies of a member's posts after their
	// username changes. A cached PostRow carries the author's name, so a rename
	// that skipped this left every cached copy showing the old name -- and those
	// entries have no TTL, so the wrong name would have been permanent rather
	// than eventually self-correcting on its own.
	postsCache PostsCache
}

func NewService(store Store, postsCache PostsCache) *Service {
	return &Service{store: store, postsCache: postsCache}
}
