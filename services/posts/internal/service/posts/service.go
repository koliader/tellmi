package posts_service

import (
	"context"

	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	"github.com/koliader/tellmi-sdk/proto/pb"
)

// Store is the slice of the database the posts service uses.
type Store interface {
	CountPosts(ctx context.Context, arg db.CountPostsParams) (int64, error)
	CreatePost(ctx context.Context, arg db.CreatePostParams) (db.Post, error)
	DeletePost(ctx context.Context, id int64) (db.Post, error)
	EditPost(ctx context.Context, arg db.EditPostParams) (db.Post, error)
	GetPostByID(ctx context.Context, id int64) (db.GetPostByIDRow, error)
	GetPostIncludingDeleted(ctx context.Context, id int64) (db.GetPostIncludingDeletedRow, error)
	ListPosts(ctx context.Context, arg db.ListPostsParams) ([]db.ListPostsRow, error)
	RestorePost(ctx context.Context, id int64) (db.Post, error)
}

// Cache holds the feed and individual posts in Redis.
type Cache interface {
	GetFeed(ctx context.Context, limit int, offset int) ([]*pb.PostRow, bool, error)
	SetFeed(ctx context.Context, posts []*pb.PostRow) error
	PrependPost(ctx context.Context, post *pb.PostRow) error
	DeleteFeed(ctx context.Context) error
	GetByID(ctx context.Context, id int64) (*pb.PostRow, error)
	SetByID(ctx context.Context, post *pb.PostRow) error
	DeleteByID(ctx context.Context, id int64) error
}

type Service struct {
	store      Store
	postsCache Cache
}

func NewService(store Store, postsCache Cache) *Service {
	return &Service{store: store, postsCache: postsCache}
}
