package posts_service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/koliader/tellmi-posts/internal/store/cache"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	"github.com/koliader/tellmi-posts/internal/transport/grpc/converter"
	errdb "github.com/koliader/tellmi-sdk/errors/db"
	errsvc "github.com/koliader/tellmi-sdk/errors/service"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
	"github.com/koliader/tellmi-sdk/token"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc/codes"
)

const (
	notFound = "post not found"

	// sortNewest and sortOldest are the two supported orderings.
	sortNewest = "newest"
	sortOldest = "oldest"

	// Bounds on the requested page size. A missing or non-positive limit
	// falls back to defaultPageLimit, and anything above maxPageLimit is
	// clamped so a client cannot ask for the whole table in one request.
	defaultPageLimit = 20
	maxPageLimit     = 100
)

// listPostsParams converts a request into sqlc parameters, normalising the
// paging window and turning the optional filters into nullable parameters so
// the query can skip them when they are unset.
func listPostsParams(req *pb.ListPostsReq) db.ListPostsParams {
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

	sortOrder := req.GetSort()
	if sortOrder != sortOldest {
		sortOrder = sortNewest
	}

	var search *string
	if s := req.GetSearch(); s != "" {
		search = &s
	}

	var categoryID *int64
	if id := req.GetCategoryId(); id > 0 {
		categoryID = &id
	}

	return db.ListPostsParams{
		Search:     search,
		CategoryID: categoryID,
		UserID:     parseUUIDFilter(req.GetUserId()),
		SortOrder:  sortOrder,
		PageOffset: int32(offset),
		PageLimit:  limit,
	}
}

// parseUUIDFilter turns the wire string into the nullable uuid the query expects.
//
// A malformed value becomes nil -- "no filter" -- rather than an error, matching
// how the other filters treat an unusable value. A profile link with a truncated
// uuid then shows the full feed instead of an error page, and the empty-string
// case needs no special handling at all.
func parseUUIDFilter(raw string) pgtype.UUID {
	if raw == "" {
		return pgtype.UUID{}
	}
	parsed, err := uuid.Parse(raw)
	if err != nil {
		log.Warn().Str("user_id", raw).Msg("ignoring unparseable userId filter")
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: parsed, Valid: true}
}

// countPostsParams mirrors the filters of listPostsParams. The sort order does
// not affect a count, so it is left out.
func countPostsParams(req *pb.ListPostsReq) db.CountPostsParams {
	var search *string
	if s := req.GetSearch(); s != "" {
		search = &s
	}

	var categoryID *int64
	if id := req.GetCategoryId(); id > 0 {
		categoryID = &id
	}

	return db.CountPostsParams{
		Search:     search,
		CategoryID: categoryID,
		UserID:     parseUUIDFilter(req.GetUserId()),
	}
}

// isCacheableFeed reports whether the request is the plain unfiltered
// newest-first listing, which is exactly what the cached feed holds. Any
// search, category filter or reverse ordering has to go to PostgreSQL, since
// the cached feed is a single unfiltered list.
func isCacheableFeed(req *pb.ListPostsReq) bool {
	return req.GetSearch() == "" &&
		req.GetCategoryId() == 0 &&
		// An author filter makes this a different query. The cache holds a single
		// unfiltered newest-first list, so serving a filtered request from it would
		// return everyone's posts on a profile page -- not a stale subset, the
		// wrong question entirely.
		req.GetUserId() == "" &&
		req.GetSort() != sortOldest
}

func (s *Service) ListPosts(
	ctx context.Context,
	req *pb.ListPostsReq,
) (*pb.ListPostsRes, error) {
	params := listPostsParams(req)

	// The count is needed on every response and is a separate, cheap indexed
	// query, so it is issued up front and its result reused on both the cached
	// and the uncached path.
	total, err := s.store.CountPosts(ctx, countPostsParams(req))
	if err != nil {
		return nil, errsvc.ErrorResponse(
			codes.Internal,
			"error to count posts: %v",
			err,
		)
	}

	if isCacheableFeed(req) {
		// 1. Windows inside the cached feed are served straight from Redis.
		if int(params.PageOffset)+int(params.PageLimit) <= cache.FeedDepth {
			cachedPosts, found, err := s.postsCache.GetFeed(
				ctx,
				int(params.PageLimit),
				int(params.PageOffset),
			)
			if err != nil {
				log.Warn().Err(err).Msg("failed to get posts feed from cache")
			}
			if found {
				return &pb.ListPostsRes{
					Posts:      cachedPosts,
					TotalCount: total,
				}, nil
			}
		}

		// 2. On a miss, refill the whole feed depth from PostgreSQL so the
		// cache ends up holding the full window, then serve from it. Only
		// unfiltered newest-first requests may write to the feed.
		dbPosts, err := s.store.ListPosts(ctx, db.ListPostsParams{
			SortOrder:  sortNewest,
			PageOffset: 0,
			PageLimit:  cache.FeedDepth,
		})
		if err != nil {
			return nil, errsvc.ErrorResponse(
				codes.Internal,
				"error to list posts: %v",
				err,
			)
		}

		posts := converter.ConvertPostRows(dbPosts)
		if err := s.postsCache.SetFeed(ctx, posts); err != nil {
			log.Warn().Err(err).Msg("failed to cache posts feed")
		}

		start := int(params.PageOffset)
		end := start + int(params.PageLimit)
		if start > len(posts) {
			start = len(posts)
		}
		if end > len(posts) {
			end = len(posts)
		}

		return &pb.ListPostsRes{
			Posts:      posts[start:end],
			TotalCount: total,
		}, nil
	}

	// 3. Filtered or reverse-sorted requests always go to PostgreSQL, and
	// never touch the cached feed.
	dbPosts, err := s.store.ListPosts(ctx, params)
	if err != nil {
		return nil, errsvc.ErrorResponse(
			codes.Internal,
			"error to list posts: %v",
			err,
		)
	}

	return &pb.ListPostsRes{
		Posts:      converter.ConvertPostRows(dbPosts),
		TotalCount: total,
	}, nil
}

func (s *Service) CreatePost(
	ctx context.Context,
	req *pb.CreatePostReq,
	payload *token.Payload,
) (*db.Post, error) {
	arg := db.CreatePostParams{
		Title:       req.GetTitle(),
		Description: req.GetDescription(),
		CategoryID:  req.GetCategoryId(),
		UserID:      payload.ID,
	}

	post, err := s.store.CreatePost(ctx, arg)
	if err != nil {
		if errdb.ErrorCode(err) == errdb.ForeignKeyViolation {
			return nil, errsvc.ErrorResponse(
				codes.NotFound,
				"invalid category or user data: %v",
				err,
			)
		}

		return nil, errsvc.ErrorResponse(
			codes.Internal,
			"error to create post: %v",
			err,
		)
	}

	// Push the new post to the head of the feed immediately (atomic LPUSH +
	// LTRIM). This makes it visible in the list with no delay and no
	// invalidation of the cached feed.
	if row, err := s.store.GetPostByID(ctx, post.ID); err == nil {
		postRow := converter.ConvertGetPostByIDRow(row)
		if err := s.postsCache.SetByID(ctx, postRow); err != nil {
			log.Warn().Err(err).Msg("failed to cache created post")
		}
		if err := s.postsCache.PrependPost(ctx, postRow); err != nil {
			log.Warn().Err(err).Msg("failed to prepend created post to feed")
		}
	} else {
		log.Warn().Err(err).Int64("post_id", post.ID).Msg("failed to load created post for cache")
	}

	return &post, nil
}

func (s *Service) GetPostByID(
	ctx context.Context,
	req *pb.GetByIDReq,
) (*pb.PostRow, error) {
	id := req.GetId()

	// 1. Try Redis cache.
	cachedPost, err := s.postsCache.GetByID(ctx, id)
	if err == nil {
		return cachedPost, nil
	}

	// Cache miss is expected.
	if !errors.Is(err, errdb.ErrCacheMiss) {
		log.Warn().
			Err(err).
			Msg("failed to get post from cache")
	}

	// 2. Get post from PostgreSQL.
	dbPost, err := s.store.GetPostByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errsvc.ErrorResponse(
				codes.NotFound,
				notFound,
			)
		}

		return nil, errsvc.ErrorResponse(
			codes.Internal,
			"error to get post: %v",
			err,
		)
	}

	// 3. Convert DB model -> protobuf model.
	post := converter.ConvertGetPostByIDRow(dbPost)

	// 4. Store result in Redis.
	if err := s.postsCache.SetByID(ctx, post); err != nil {
		log.Warn().
			Err(err).
			Msg("failed to cache post")
	}

	// 5. Return response.
	return post, nil
}

func (s *Service) EditPost(
	ctx context.Context,
	req *pb.EditPostReq,
	payload *token.Payload,
) (*db.Post, error) {
	// 1. Get existing post to check ownership.
	post, err := s.store.GetPostByID(ctx, req.GetId())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errsvc.ErrorResponse(
				codes.NotFound,
				notFound,
			)
		}

		return nil, errsvc.ErrorResponse(
			codes.Internal,
			"error to get post: %v",
			err,
		)
	}

	// 2. Check ownership. Administrators may edit any post.
	if !payload.CanModify(post.UserID) {
		return nil, errsvc.ErrorResponse(
			codes.PermissionDenied,
			"you have no access to change this post",
		)
	}

	// 3. Update PostgreSQL.
	arg := db.EditPostParams{
		ID:          req.GetId(),
		Title:       req.GetTitle(),
		Description: req.GetDescription(),
		CategoryID:  req.GetCategoryId(),
	}

	updatedPost, err := s.store.EditPost(ctx, arg)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errsvc.ErrorResponse(
				codes.NotFound,
				notFound,
			)
		}

		if errdb.ErrorCode(err) == errdb.ForeignKeyViolation {
			return nil, errsvc.ErrorResponse(
				codes.NotFound,
				"invalid category data: %v",
				err,
			)
		}

		return nil, errsvc.ErrorResponse(
			codes.Internal,
			"error to edit post: %v",
			err,
		)
	}

	// 4. Invalidate individual post cache.
	if err := s.postsCache.DeleteByID(ctx, req.GetId()); err != nil {
		log.Warn().
			Err(err).
			Msg("failed to invalidate post cache")
	}

	// 5. Updating a post can change the cached feed.
	if err := s.postsCache.DeleteFeed(ctx); err != nil {
		log.Warn().
			Err(err).
			Msg("failed to invalidate posts feed cache")
	}

	return &updatedPost, nil
}

func (s *Service) DeletePost(
	ctx context.Context,
	req *pb.GetByIDReq,
	payload *token.Payload,
) error {
	// 1. Get post to check ownership.
	post, err := s.store.GetPostByID(ctx, req.GetId())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errsvc.ErrorResponse(
				codes.NotFound,
				notFound,
			)
		}

		return errsvc.ErrorResponse(
			codes.Internal,
			"error to get post: %v",
			err,
		)
	}

	// 2. Check ownership. Administrators may delete any post.
	if !payload.CanModify(post.UserID) {
		return errsvc.ErrorResponse(
			codes.PermissionDenied,
			"you have no access to delete this post",
		)
	}

	// 3. Stamp the row deleted rather than removing it.
	//
	// The row survives so the client can offer an undo, and undo has to restore
	// the same post: recreating it would mint a new id, drop every comment, and
	// break any link already shared. A hard delete makes that impossible.
	if _, err := s.store.DeletePost(ctx, req.GetId()); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errsvc.ErrorResponse(
				codes.NotFound,
				notFound,
			)
		}

		return errsvc.ErrorResponse(
			codes.Internal,
			"error to delete post: %v",
			err,
		)
	}

	s.invalidatePost(ctx, req.GetId())

	return nil
}

/*
 * RestorePost brings back a soft-deleted post.
 *
 * Reuses the same ownership check as the delete, deliberately: a member who
 * cannot delete a post cannot un-delete one either, and an administrator can do
 * both. The post is read with the plain row read rather than GetPostByID, because
 * the by-id read hides deleted posts -- which is exactly the row this needs.
 */
func (s *Service) RestorePost(
	ctx context.Context,
	req *pb.GetByIDReq,
	payload *token.Payload,
) error {
	post, err := s.store.GetPostIncludingDeleted(ctx, req.GetId())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errsvc.ErrorResponse(codes.NotFound, notFound)
		}
		return errsvc.ErrorResponse(codes.Internal, "error to get post: %v", err)
	}

	if !payload.CanModify(post.UserID) {
		return errsvc.ErrorResponse(
			codes.PermissionDenied,
			"you have no access to restore this post",
		)
	}

	// No rows means it was never deleted, or is live already. Both are the state
	// the caller asked for, so this is a success rather than a 404 -- an undo that
	// reports failure for a post that is already back would be a worse answer
	// than silence.
	if _, err := s.store.RestorePost(ctx, req.GetId()); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errsvc.ErrorResponse(codes.NotFound, notFound)
		}
		return errsvc.ErrorResponse(codes.Internal, "error to restore post: %v", err)
	}

	s.invalidatePost(ctx, req.GetId())

	return nil
}

// invalidatePost drops both caches a deleted or restored post lives in.
//
// The feed as well as the row, because the post's absence from or presence in the
// listing is the other half of the change: a feed page cached before the delete
// would keep offering a post that no longer opens, and one cached before the
// restore would keep omitting a post that does.
func (s *Service) invalidatePost(ctx context.Context, id int64) {
	if err := s.postsCache.DeleteByID(ctx, id); err != nil {
		log.Warn().Err(err).Int64("post_id", id).Msg("failed to invalidate post cache")
	}
	if err := s.postsCache.DeleteFeed(ctx); err != nil {
		log.Warn().Err(err).Msg("failed to invalidate posts feed cache")
	}
}
