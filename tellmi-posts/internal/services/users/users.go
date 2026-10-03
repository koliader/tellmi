package users_service

import (
	"context"
	"errors"

	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	errdb "github.com/koliader/tellmi-sdk/errors/db"
	errsvc "github.com/koliader/tellmi-sdk/errors/service"
	"github.com/koliader/tellmi-sdk/rabbitmq"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc/codes"
)

const userNotFound = "user not fond"

// toTimestamptz converts the event's optional timestamp for the query, keeping
// the invalid value that means NULL explicit rather than defaulting to the zero
// time -- a zero timestamp would render as a bogus cache-busting version.
func toTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func (s *Service) CreateUser(ctx context.Context, req *rabbitmq.UserCreated) (*db.User, error) {
	arg := db.CreateUserParams{
		ID:       req.ID,
		Username: req.Username,
	}
	user, err := s.store.CreateUser(ctx, arg)
	if err == nil {
		return &user, nil
	}

	// duplicate id: INSERT ... ON CONFLICT DO NOTHING returns no row; treat a
	// redelivered event as a no-op success and return the existing user
	if errors.Is(err, pgx.ErrNoRows) {
		existing, getErr := s.store.GetUser(ctx, req.ID)
		if getErr != nil {
			return nil, errsvc.ErrorResponse(codes.Internal, "error to get user after duplicate create: %v", getErr)
		}
		return &existing, nil
	}

	if errdb.ErrorCode(err) == errdb.UniqueViolation {
		return nil, errsvc.ErrorResponse(codes.AlreadyExists, "user with this username already exists")
	}
	return nil, errsvc.ErrorResponse(codes.Internal, "error to create user: %v", err)
}

func (s *Service) UpdateUser(ctx context.Context, req *rabbitmq.UserUpdated) (*db.User, error) {
	/*
	 * The event carries the username and the avatar state together, so both are
	 * written in one statement. Two statements would let a consumer crash between
	 * them and leave a row claiming a picture version the client cannot name.
	 *
	 * The two are normalised to agree: has_avatar follows the timestamp rather
	 * than being taken on trust, so a publisher that sets the flag without a
	 * timestamp cannot leave a row pointing at a version that does not exist.
	 */
	avatarSet := req.AvatarUpdatedAt != nil
	arg := db.UpdateUserParams{
		ID:              req.ID,
		NewUsername:     req.NewUsername,
		HasAvatar:       &avatarSet,
		AvatarUpdatedAt: toTimestamptz(req.AvatarUpdatedAt),
	}
	postIDs, err := s.store.ListPostIdsByUser(ctx, req.ID)
	if err != nil {
		return nil, errsvc.ErrorResponse(codes.Internal, "error to list posts by user: %v", err)
	}

	user, err := s.store.UpdateUser(ctx, arg)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, errsvc.ErrorResponse(codes.NotFound, userNotFound)
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to update user: %v", err)
	}

	/*
	 * After the write, never before: invalidating first would let a concurrent
	 * read repopulate the cache from the pre-rename row, and that copy would then
	 * sit there with no TTL carrying the old name again.
	 *
	 * The feed is dropped alongside the individual posts because a cached feed
	 * page embeds the same denormalised name, and the member's posts may be
	 * spread across any of the cached pages.
	 *
	 * This also covers an avatar change, which arrives on the same event: a cached
	 * PostRow carries whether the author has a picture, so a row written before an
	 * upload would keep drawing an initial. The version is in the URL, so the
	 * browser would fetch a new image -- for an author the cached row still claims
	 * has none.
	 */
	s.invalidatePosts(ctx, postIDs)

	return &user, nil
}

func (s *Service) invalidatePosts(ctx context.Context, postIDs []int64) {
	for _, id := range postIDs {
		if err := s.postsCache.DeleteByID(ctx, id); err != nil {
			log.Warn().Err(err).Int64("post_id", id).Msg("failed to invalidate post cache after username change")
		}
	}
	if err := s.postsCache.DeleteFeed(ctx); err != nil {
		log.Warn().Err(err).Msg("failed to invalidate posts feed cache after username change")
	}
}

func (s *Service) GetUser(ctx context.Context, username *string) (*db.User, error) {
	user, err := s.store.GetUserByUsername(ctx, *username)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, errsvc.ErrorResponse(codes.NotFound, userNotFound)
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to get user: %v", err)
	}
	return &user, nil
}
