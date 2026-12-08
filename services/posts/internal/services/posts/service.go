package posts_service

import (
	"github.com/koliader/tellmi-posts/internal/lib/config"
	users_service "github.com/koliader/tellmi-posts/internal/services/users"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	redisclient "github.com/koliader/tellmi-posts/internal/store/redis"
)

type Service struct {
	store         db.Store
	config        config.Config
	users_service *users_service.Service
	postsCache    *PostsCache
}

func NewService(store db.Store, config config.Config, redis *redisclient.Client) *Service {
	postsCache := NewPostsCache(redis)
	// The users service is handed the same cache instance rather than nil: it
	// needs it to drop cached posts when a member renames, and sharing the
	// instance keeps the invalidation path in one place. PostsCache is stateless
	// beyond the redis client, so this is the same object by construction.
	usersService := users_service.NewService(store, config, postsCache)
	return &Service{store, config, usersService, postsCache}
}
