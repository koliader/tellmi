package categories_service

import (
	"context"

	"github.com/jackc/pgx/v5"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	apperr "github.com/koliader/tellmi-sdk/errors"
	errdb "github.com/koliader/tellmi-sdk/errors/db"
	"github.com/rs/zerolog/log"
)

const (
	fallbackCategoryName  = "Unknown"
	fallbackCategoryColor = "#71717a"
)

func (s *Service) CreateCategory(ctx context.Context, name, color string) (*db.Category, error) {
	arg := db.CreateCategoryParams{
		Name:  name,
		Color: color,
	}
	category, err := s.store.CreateCategory(ctx, arg)
	if err != nil {
		if isNameConflict(err) {
			return nil, apperr.New(apperr.AlreadyExists, "category with this name already exists")
		}
		return nil, apperr.New(apperr.Internal, "error to create category: %v", err)
	}
	return &category, nil
}

func (s *Service) ListCategories(ctx context.Context) (*[]db.Category, error) {
	categories, err := s.store.ListCategories(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Internal, "error to create category")
	}
	return &categories, nil
}

func (s *Service) EditCategory(ctx context.Context, req EditCategoryParams) error {
	arg := db.EditCategoryParams{
		ID:    req.ID,
		Name:  req.Name,
		Color: req.Color,
	}
	err := s.store.EditCategory(ctx, arg)
	if err != nil {
		if err == pgx.ErrNoRows {
			return apperr.New(apperr.NotFound, "category not found")
		}
		if isNameConflict(err) {
			return apperr.New(apperr.AlreadyExists, "category with this name already exists")
		}
		return err
	}

	postIDs, err := s.store.ListPostIdsByCategory(ctx, req.ID)
	if err != nil {
		return apperr.New(apperr.Internal, "error to list category posts")
	}
	s.invalidatePosts(ctx, postIDs)
	return nil
}

func isNameConflict(err error) bool {
	return errdb.UniqueViolation == errdb.ErrorCode(err) &&
		errdb.ConstraintName(err) == "categories_name_key"
}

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

func (s *Service) DeleteCategory(ctx context.Context, id int64) error {
	_, err := s.store.GetCategoryById(ctx, id)
	if err != nil {
		if err == pgx.ErrNoRows {
			return apperr.New(apperr.NotFound, "category not found")
		}
		return apperr.New(apperr.Internal, "error to get category")
	}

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

		if fallbackID == id {
			if err := q.DeleteCategory(ctx, id); err != nil {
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
				CategoryID:   id,
				CategoryID_2: replacementID,
			})
			return err
		}

		affectedPostIDs, err = q.ReassignPostsCategory(ctx, db.ReassignPostsCategoryParams{
			CategoryID:   id,
			CategoryID_2: fallbackID,
		})
		if err != nil {
			return err
		}
		return q.DeleteCategory(ctx, id)
	})
	if err != nil {
		if _, ok := apperr.As(err); ok {
			return err
		}
		return apperr.New(apperr.Internal, "error to delete category")
	}

	s.invalidatePosts(ctx, affectedPostIDs)
	return nil
}

type EditCategoryParams struct {
	ID    int64
	Name  string
	Color string
}
