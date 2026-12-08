package comments_service

import (
	"github.com/koliader/tellmi-posts/internal/lib/config"
	posts_service "github.com/koliader/tellmi-posts/internal/services/posts"
	users_service "github.com/koliader/tellmi-posts/internal/services/users"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	redisclient "github.com/koliader/tellmi-posts/internal/store/redis"
)

type Service struct {
	store         db.Store
	config        config.Config
	users_service *users_service.Service
	// postsCache is used to drop the cached copy of a post whenever its
	// comment count changes, since the cached PostRow carries commentsCount.
	postsCache *posts_service.PostsCache
}

func NewService(
	store db.Store,
	config config.Config,
	redis *redisclient.Client,
) *Service {
	postsCache := posts_service.NewPostsCache(redis)
	// Same reasoning as the posts service: the users service needs the cache to
	// invalidate a renamed member's posts, so it gets a real one, not nil.
	usersService := users_service.NewService(store, config, postsCache)
	return &Service{
		store:         store,
		config:        config,
		users_service: usersService,
		postsCache:    postsCache,
	}
}
