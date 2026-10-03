package categories_service

import (
	"context"

	"github.com/jackc/pgx/v5"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	errdb "github.com/koliader/tellmi-sdk/errors/db"
	errsvc "github.com/koliader/tellmi-sdk/errors/service"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Service) CreateCategory(ctx context.Context, req *pb.CreateCategoryReq) (*db.Category, error) {
	arg := db.CreateCategoryParams{
		Name:  req.GetName(),
		Color: req.GetColor(),
	}
	category, err := s.store.CreateCategory(ctx, arg)
	if err != nil {
		if isNameConflict(err) {
			return nil, errsvc.ErrorResponse(codes.AlreadyExists, "category with this name already exists")
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to create category")
	}
	return &category, nil
}

func (s *Service) ListCategories(ctx context.Context) (*[]db.Category, error) {
	categories, err := s.store.ListCategories(ctx)
	if err != nil {
		return nil, errsvc.ErrorResponse(codes.Internal, "error to create category")
	}
	return &categories, nil
}

func (s *Service) EditCategory(ctx context.Context, req *pb.EditCategoryReq) error {
	arg := db.EditCategoryParams{
		ID:    req.GetId(),
		Name:  req.GetName(),
		Color: req.GetColor(),
	}
	err := s.store.EditCategory(ctx, arg)
	if err != nil {
		if err == pgx.ErrNoRows {
			return errsvc.ErrorResponse(codes.NotFound, "category not found")
		}
		if isNameConflict(err) {
			return errsvc.ErrorResponse(codes.AlreadyExists, "category with this name already exists")
		}
		return err
	}

	// The posts themselves are untouched by a rename, but a cached PostRow holds
	// a copy of the category name and colour, so every cached post in this
	// category is now stale even though no post row changed.
	postIDs, err := s.store.ListPostIdsByCategory(ctx, req.GetId())
	if err != nil {
		return errsvc.ErrorResponse(codes.Internal, "error to list category posts")
	}
	s.invalidatePosts(ctx, postIDs)
	return nil
}

// fallbackCategoryName is the category that absorbs posts when the category
// they were filed under is deleted. The category itself is always really
// deleted; only its posts move.
const (
	fallbackCategoryName  = "Unknown"
	fallbackCategoryColor = "#71717a"
)

// isNameConflict reports whether err is specifically the unique violation on the
// category name. A unique violation on any other constraint -- most likely
// `categories_pkey`, when the identity sequence has fallen behind the rows
// already in the table -- is a different fault and must not be reported to the
// caller as a duplicate name.
func isNameConflict(err error) bool {
	return errdb.UniqueViolation == errdb.ErrorCode(err) &&
		errdb.ConstraintName(err) == "categories_name_key"
}

// invalidatePosts drops the cached copies of the given posts and of the feed.
//
// A cached PostRow embeds its category's name and colour, so any category change
// makes those cached copies wrong. The per-post entries are written with no TTL,
// so without this they would keep serving the old name indefinitely -- the post
// page would show a category that no longer exists while the feed, which only
// serves from cache once it holds `feedDepth` entries, showed the correct one.
//
// Called after the transaction commits: invalidating earlier would let a
// concurrent read repopulate the cache from the pre-commit state.
func (s *Service) invalidatePosts(ctx context.Context, postIDs []int64) {
	for _, id := range postIDs {
		if err := s.postsCache.DeleteByID(ctx, id); err != nil {
			log.Warn().Err(err).Int64("post_id", id).Msg("failed to invalidate post cache")
		}
	}
	if err := s.postsCache.DeleteFeed(ctx); err != nil {
		log.Warn().Err(err).Msg("failed to invalidate posts feed cache")
	}
}

func (s *Service) DeleteCategory(ctx context.Context, req *pb.GetByIDReq) error {
	_, err := s.store.GetCategoryById(ctx, req.GetId())
	if err != nil {
		if err == pgx.ErrNoRows {
			return errsvc.ErrorResponse(codes.NotFound, "category not found")
		}
		return errsvc.ErrorResponse(codes.Internal, "error to get category")
	}

	// Posts have no foreign key to categories, so a delete has to move them
	// somewhere first. Both statements share one transaction: if the delete
	// failed after the reassignment committed, every post in this category would
	// have been moved while the category still existed.
	var affectedPostIDs []int64
	err = s.store.WithTx(ctx, func(q *db.Queries) error {
		affectedPostIDs = nil
		fallbackID, err := q.EnsureFallbackCategory(ctx, db.EnsureFallbackCategoryParams{
			Name:  fallbackCategoryName,
			Color: fallbackCategoryColor,
		})
		if err != nil {
			return err
		}

		if fallbackID == req.GetId() {
			// Deleting the fallback itself. Its posts cannot be moved onto the row
			// that is about to disappear, and there is no second row allowed to
			// share the reserved name, so the row is deleted first, an identical
			// replacement is inserted under a fresh id, and the posts are
			// re-pointed at that. The delete still succeeds unconditionally and
			// nothing is left orphaned -- which is the whole contract here: an
			// admin never has to move posts out by hand first.
			if err := q.DeleteCategory(ctx, req.GetId()); err != nil {
				return err
			}
			replacementID, err := q.EnsureFallbackCategory(ctx, db.EnsureFallbackCategoryParams{
				Name:  fallbackCategoryName,
				Color: fallbackCategoryColor,
			})
			if err != nil {
				return err
			}
			affectedPostIDs, err = q.ReassignPostsCategory(ctx, db.ReassignPostsCategoryParams{
				CategoryID:   req.GetId(),
				CategoryID_2: replacementID,
			})
			return err
		}

		affectedPostIDs, err = q.ReassignPostsCategory(ctx, db.ReassignPostsCategoryParams{
			CategoryID:   req.GetId(),
			CategoryID_2: fallbackID,
		})
		if err != nil {
			return err
		}
		return q.DeleteCategory(ctx, req.GetId())
	})
	if err != nil {
		// A guard or lookup failure already carries its own gRPC code; only a
		// raw storage error needs wrapping.
		if _, isStatus := status.FromError(err); isStatus {
			return err
		}
		return errsvc.ErrorResponse(codes.Internal, "error to delete category")
	}

	// Committed, so the cache can be dropped now. Doing it inside the
	// transaction would let a concurrent read refill the cache with the
	// pre-commit category and leave the stale name in place anyway.
	s.invalidatePosts(ctx, affectedPostIDs)
	return nil
}
