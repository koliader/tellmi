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

const (
	fallbackCategoryName  = "Unknown"
	fallbackCategoryColor = "#71717a"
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
		return nil, errsvc.ErrorResponse(codes.Internal, "error to create category: %v", err)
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

	postIDs, err := s.store.ListPostIdsByCategory(ctx, req.GetId())
	if err != nil {
		return errsvc.ErrorResponse(codes.Internal, "error to list category posts")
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

func (s *Service) DeleteCategory(ctx context.Context, req *pb.GetByIDReq) error {
	_, err := s.store.GetCategoryById(ctx, req.GetId())
	if err != nil {
		if err == pgx.ErrNoRows {
			return errsvc.ErrorResponse(codes.NotFound, "category not found")
		}
		return errsvc.ErrorResponse(codes.Internal, "error to get category")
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

		if fallbackID == req.GetId() {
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
		if _, isStatus := status.FromError(err); isStatus {
			return err
		}
		return errsvc.ErrorResponse(codes.Internal, "error to delete category")
	}

	s.invalidatePosts(ctx, affectedPostIDs)
	return nil
}
