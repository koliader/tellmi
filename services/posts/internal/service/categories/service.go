package categories_service

import (
	"context"

	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
)

// Store is the slice of the database the categories service uses.
type Store interface {
	CreateCategory(ctx context.Context, arg db.CreateCategoryParams) (db.Category, error)
	EditCategory(ctx context.Context, arg db.EditCategoryParams) error
	GetCategoryById(ctx context.Context, id int64) (db.Category, error)
	ListCategories(ctx context.Context) ([]db.Category, error)
	ListPostIdsByCategory(ctx context.Context, categoryID int64) ([]int64, error)
	WithTx(ctx context.Context, fn func(*db.Queries) error) error
}

// PostsCache is the part of the posts cache a category change reaches: a
// cached PostRow carries the category's name and colour.
type PostsCache interface {
	DeleteByID(ctx context.Context, id int64) error
	DeleteFeed(ctx context.Context) error
}

type Service struct {
	store Store
	// postsCache is used to drop cached copies of the posts a category affects.
	// A cached PostRow carries the category's name and colour, so a category
	// rename, recolour or delete leaves every cached copy of its posts showing
	// the old values -- with no TTL on those entries, so indefinitely.
	postsCache PostsCache
}

func NewService(store Store, postsCache PostsCache) *Service {
	return &Service{store: store, postsCache: postsCache}
}
