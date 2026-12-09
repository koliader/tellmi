package comments_service

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
)

// Store is the slice of the database the comments service uses.
type Store interface {
	CountCommentsByUser(ctx context.Context, userID pgtype.UUID) (int64, error)
	CreateComment(ctx context.Context, arg db.CreateCommentParams) (db.Comment, error)
	DeleteComment(ctx context.Context, id int64) error
	EditComment(ctx context.Context, arg db.EditCommentParams) (db.Comment, error)
	GetComment(ctx context.Context, id int64) (db.Comment, error)
	ListCommentsByPost(ctx context.Context, postID int64) ([]db.ListCommentsByPostRow, error)
	ListCommentsByUser(ctx context.Context, arg db.ListCommentsByUserParams) ([]db.ListCommentsByUserRow, error)
}

// PostsCache is the part of the posts cache a comment reaches: a cached
// PostRow carries commentsCount, both on its own and inside the feed.
type PostsCache interface {
	DeletePostsAndFeed(ctx context.Context, ids []int64) error
}

type Service struct {
	store Store
	// postsCache is used to drop the cached copy of a post whenever its
	// comment count changes, since the cached PostRow carries commentsCount.
	postsCache PostsCache
}

func NewService(store Store, postsCache PostsCache) *Service {
	return &Service{store: store, postsCache: postsCache}
}
