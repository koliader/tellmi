package users_service

import (
	"context"

	"github.com/koliader/tellmi-posts/internal/lib/config"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
)

/*
 * PostsCache is the narrow slice of the posts cache this service needs.
 *
 * Declared here rather than taking *posts.PostsCache directly, because the
 * concrete type would make this package depend on the posts service, which
 * already depends on this one -- an import cycle. Go interfaces are structural,
 * so *posts.PostsCache satisfies this without either package naming the other.
 * The check is implicit: the wiring in server.go passes a *posts.PostsCache into
 * NewService, which stops compiling the moment a signature there stops matching.
 *
 * Narrowing it also documents the coupling: this service can only ever drop a
 * cached post, never populate or read one, which is exactly the extent to which
 * a username change reaches into the posts cache.
 */
type PostsCache interface {
	DeleteByID(ctx context.Context, id int64) error
	DeleteFeed(ctx context.Context) error
}

type Service struct {
	config config.Config
	store  db.Store
	// postsCache exists to drop cached copies of a member's posts after their
	// username changes. A cached PostRow carries the author's name, so a rename
	// that skipped this left every cached copy showing the old name -- and those
	// entries have no TTL, so the wrong name would have been permanent rather
	// than eventually self-correcting on its own.
	postsCache PostsCache
}

func NewService(store db.Store, config config.Config, postsCache PostsCache) *Service {
	return &Service{config, store, postsCache}
}
