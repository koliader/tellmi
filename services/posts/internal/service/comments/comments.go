package comments_service

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	apperr "github.com/koliader/tellmi-sdk/errors"
	errdb "github.com/koliader/tellmi-sdk/errors/db"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
	"github.com/koliader/tellmi-sdk/token"
	"github.com/rs/zerolog/log"
)

const notFound = "comment not found"

// Paging bounds, matching the posts service so both paged listings in the app
// behave the same. Declared here rather than imported: the posts package
// imports this one, so reaching across would be a cycle.
const (
	defaultPageLimit = 20
	maxPageLimit     = 100
)

func (s *Service) CreateComment(ctx context.Context, req *pb.CreateCommentReq, payload *token.Payload) (*db.Comment, error) {
	arg := db.CreateCommentParams{
		Comment: req.GetComment(),
		PostID:  req.GetPostId(),
		UserID:  payload.ID,
	}
	comment, err := s.store.CreateComment(ctx, arg)
	if err != nil {
		if errdb.ErrorCode(err) == errdb.ForeignKeyViolation {
			return nil, apperr.New(apperr.NotFound, "invalid post or user data")
		}
		return nil, apperr.New(apperr.Internal, "error to create comment: %v", err)
	}

	// The cached PostRow carries commentsCount, so it is now stale.
	s.invalidatePostCache(ctx, req.GetPostId())

	return &comment, nil
}

func (s *Service) invalidatePostCache(ctx context.Context, postID int64) {
	if err := s.postsCache.DeleteByID(ctx, postID); err != nil {
		log.Warn().Err(err).Int64("post_id", postID).Msg("failed to invalidate post cache after comment change")
	}
}

func (s *Service) ListCommentsByUser(
	ctx context.Context,
	req *pb.ListCommentsByUserReq,
) (*[]db.ListCommentsByUserRow, int64, error) {
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return nil, 0, apperr.New(apperr.InvalidArgument, "invalid user id")
	}

	limit := req.GetLimit()
	if limit <= 0 {
		limit = defaultPageLimit
	}
	if limit > maxPageLimit {
		limit = maxPageLimit
	}

	offset := req.GetOffset()
	if offset < 0 {
		offset = 0
	}

	total, err := s.store.CountCommentsByUser(ctx, pgtype.UUID{Bytes: userID, Valid: true})
	if err != nil {
		return nil, 0, apperr.New(apperr.Internal, "error to count comments: %v", err)
	}

	rows, err := s.store.ListCommentsByUser(ctx, db.ListCommentsByUserParams{
		UserID:     pgtype.UUID{Bytes: userID, Valid: true},
		PageOffset: int32(offset),
		PageLimit:  int32(limit),
	})
	if err != nil {
		return nil, 0, apperr.New(apperr.Internal, "error to list comments: %v", err)
	}
	return &rows, total, nil
}

func (s *Service) ListCommentsByPost(ctx context.Context, req *pb.GetByIDReq) (*[]db.ListCommentsByPostRow, error) {
	comments, err := s.store.ListCommentsByPost(ctx, req.GetId())
	if err != nil {
		return nil, apperr.New(apperr.Internal, "error to list comments: %v", err)
	}
	return &comments, nil
}

func (s *Service) EditComment(ctx context.Context, req *pb.EditCommentReq, payload *token.Payload) (*db.Comment, error) {
	comment, err := s.store.GetComment(ctx, req.GetId())
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperr.New(apperr.NotFound, notFound)
		}
		return nil, apperr.New(apperr.Internal, "error to get comment: %v", err)
	}
	if !payload.CanModify(comment.UserID) {
		return nil, apperr.New(apperr.PermissionDenied, "you have no access to edit this comment")
	}
	arg := db.EditCommentParams{
		ID:         req.GetId(),
		NewComment: req.GetComment(),
	}
	updatedComment, err := s.store.EditComment(ctx, arg)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperr.New(apperr.NotFound, notFound)
		}
		return nil, apperr.New(apperr.Internal, "error to edit comment: %v", err)
	}
	return &updatedComment, nil
}

func (s *Service) DeleteComment(ctx context.Context, req *pb.GetByIDReq, payload *token.Payload) error {
	comment, err := s.store.GetComment(ctx, req.GetId())
	if err != nil {
		if err == pgx.ErrNoRows {
			return apperr.New(apperr.NotFound, notFound)
		}
		return apperr.New(apperr.Internal, "error to get comment: %v", err)
	}
	if !payload.CanModify(comment.UserID) {
		return apperr.New(apperr.PermissionDenied, "you have no access to delete this comment")
	}
	err = s.store.DeleteComment(ctx, req.GetId())
	if err != nil {
		if err == pgx.ErrNoRows {
			return apperr.New(apperr.NotFound, notFound)
		}
		return apperr.New(apperr.Internal, "error to delete comment: %v", err)
	}

	// The cached PostRow carries commentsCount, so it is now stale.
	s.invalidatePostCache(ctx, comment.PostID)

	return nil
}
