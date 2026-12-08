package categories_service

import (
	"github.com/koliader/tellmi-posts/internal/lib/config"
	posts_service "github.com/koliader/tellmi-posts/internal/services/posts"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	redisclient "github.com/koliader/tellmi-posts/internal/store/redis"
)

type Service struct {
	config config.Config
	store  db.Store
	// postsCache is used to drop cached copies of the posts a category affects.
	// A cached PostRow carries the category's name and colour, so a category
	// rename, recolour or delete leaves every cached copy of its posts showing
	// the old values -- with no TTL on those entries, so indefinitely.
	postsCache *posts_service.PostsCache
}

func NewServer(config config.Config, store db.Store, redis *redisclient.Client) *Service {
	return &Service{config, store, posts_service.NewPostsCache(redis)}
}
