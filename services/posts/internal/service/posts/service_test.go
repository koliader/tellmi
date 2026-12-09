package posts_service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/koliader/tellmi-posts/internal/domain"
	"github.com/koliader/tellmi-posts/internal/store/cache"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	apperr "github.com/koliader/tellmi-sdk/errors"
	"github.com/koliader/tellmi-sdk/token"
)

type fakeStore struct {
	posts    map[int64]db.GetPostByIDRow
	list     []db.ListPostsRow
	count    int64
	edited   []db.EditPostParams
	deleted  []int64
	listArgs []db.ListPostsParams
}

func (s *fakeStore) CountPosts(context.Context, db.CountPostsParams) (int64, error) {
	return s.count, nil
}

func (s *fakeStore) CreatePost(context.Context, db.CreatePostParams) (db.Post, error) {
	panic("not used")
}

func (s *fakeStore) DeletePost(_ context.Context, id int64) (db.Post, error) {
	s.deleted = append(s.deleted, id)
	return db.Post{ID: id}, nil
}

func (s *fakeStore) EditPost(_ context.Context, arg db.EditPostParams) (db.Post, error) {
	s.edited = append(s.edited, arg)
	return db.Post{ID: arg.ID, Title: arg.Title, Description: arg.Description, CategoryID: arg.CategoryID}, nil
}

func (s *fakeStore) GetPostByID(_ context.Context, id int64) (db.GetPostByIDRow, error) {
	row, ok := s.posts[id]
	if !ok {
		return db.GetPostByIDRow{}, pgx.ErrNoRows
	}
	return row, nil
}

func (s *fakeStore) GetPostIncludingDeleted(context.Context, int64) (db.GetPostIncludingDeletedRow, error) {
	panic("not used")
}

func (s *fakeStore) ListPosts(_ context.Context, arg db.ListPostsParams) ([]db.ListPostsRow, error) {
	s.listArgs = append(s.listArgs, arg)
	return s.list, nil
}

func (s *fakeStore) RestorePost(context.Context, int64) (db.Post, error) { panic("not used") }

type fakeCache struct {
	byID        map[int64]*domain.PostRow
	feed        []*domain.PostRow
	feedFound   bool
	deletedIDs  []int64
	feedDropped int
}

func newFakeCache() *fakeCache { return &fakeCache{byID: map[int64]*domain.PostRow{}} }

func (c *fakeCache) GetFeed(_ context.Context, limit, offset int, _ int64) ([]*domain.PostRow, bool, error) {
	if !c.feedFound {
		return nil, false, nil
	}
	return c.feed[offset:min(offset+limit, len(c.feed))], true, nil
}

func (c *fakeCache) SetFeed(_ context.Context, posts []*domain.PostRow) error {
	c.feed, c.feedFound = posts, true
	return nil
}

func (c *fakeCache) PrependPost(context.Context, *domain.PostRow) error { return nil }

func (c *fakeCache) DeleteFeed(context.Context) error {
	c.feedDropped++
	return nil
}

func (c *fakeCache) GetByID(_ context.Context, id int64) (*domain.PostRow, error) {
	if p, ok := c.byID[id]; ok {
		return p, nil
	}
	return nil, cache.ErrCacheMiss
}

func (c *fakeCache) SetByID(_ context.Context, post *domain.PostRow) error {
	c.byID[post.ID] = post
	return nil
}

func (c *fakeCache) DeleteByID(_ context.Context, id int64) error {
	c.deletedIDs = append(c.deletedIDs, id)
	delete(c.byID, id)
	return nil
}

func requireAppErr(t *testing.T, err error, code apperr.Code, msg string) {
	t.Helper()
	e, ok := apperr.As(err)
	require.True(t, ok, "want *apperr.Error, got %v", err)
	require.Equal(t, code, e.Code)
	require.Equal(t, msg, e.Message)
}

func storedPost(id int64, owner uuid.UUID) db.GetPostByIDRow {
	return db.GetPostByIDRow{
		ID: id, Title: "t", Description: "d", CreatedAt: time.UnixMilli(1700000000000),
		UserID: owner, Username: "alice", CategoryID: 3, CategoryName: "c", CategoryColor: "#123456",
	}
}

func TestGetPostByIDReadsThroughCache(t *testing.T) {
	owner := uuid.New()
	store := &fakeStore{posts: map[int64]db.GetPostByIDRow{7: storedPost(7, owner)}}
	cache := newFakeCache()
	svc := NewService(store, cache)
	ctx := context.Background()

	post, err := svc.GetPostByID(ctx, 7)
	require.NoError(t, err)
	require.Equal(t, &domain.PostRow{
		ID: 7, Title: "t", Description: "d",
		User:      &domain.Author{ID: owner.String(), Username: "alice"},
		Category:  &domain.PostCategory{ID: 3, Name: "c", Color: "#123456"},
		CreatedAt: 1700000000000,
	}, post)
	require.Same(t, post, cache.byID[7], "a miss fills the cache")

	// A cached copy is served without reaching the database.
	delete(store.posts, 7)
	again, err := svc.GetPostByID(ctx, 7)
	require.NoError(t, err)
	require.Same(t, post, again)

	_, err = svc.GetPostByID(ctx, 8)
	requireAppErr(t, err, apperr.NotFound, "post not found")
}

func TestEditPostPermissionsAndInvalidation(t *testing.T) {
	owner := uuid.New()
	store := &fakeStore{posts: map[int64]db.GetPostByIDRow{7: storedPost(7, owner)}}
	cache := newFakeCache()
	svc := NewService(store, cache)
	ctx := context.Background()
	req := EditPostParams{ID: 7, Title: "new", Description: "body", CategoryID: 3}

	_, err := svc.EditPost(ctx, req, &token.Payload{ID: uuid.New(), Role: "USER"})
	requireAppErr(t, err, apperr.PermissionDenied, "you have no access to change this post")
	require.Empty(t, store.edited)

	_, err = svc.EditPost(ctx, EditPostParams{ID: 8}, &token.Payload{ID: owner})
	requireAppErr(t, err, apperr.NotFound, "post not found")

	post, err := svc.EditPost(ctx, req, &token.Payload{ID: owner, Role: "USER"})
	require.NoError(t, err)
	require.Equal(t, "new", post.Title)
	require.Equal(t, []int64{7}, cache.deletedIDs)
	require.Equal(t, 1, cache.feedDropped)

	// An administrator may edit anyone's post.
	_, err = svc.EditPost(ctx, req, &token.Payload{ID: uuid.New(), Role: "ADMIN"})
	require.NoError(t, err)
}

func TestDeletePostPermissions(t *testing.T) {
	owner := uuid.New()
	store := &fakeStore{posts: map[int64]db.GetPostByIDRow{7: storedPost(7, owner)}}
	cache := newFakeCache()
	svc := NewService(store, cache)
	ctx := context.Background()

	err := svc.DeletePost(ctx, 7, &token.Payload{ID: uuid.New(), Role: "USER"})
	requireAppErr(t, err, apperr.PermissionDenied, "you have no access to delete this post")
	require.Empty(t, store.deleted)

	require.NoError(t, svc.DeletePost(ctx, 7, &token.Payload{ID: owner, Role: "USER"}))
	require.Equal(t, []int64{7}, store.deleted)
	require.Equal(t, []int64{7}, cache.deletedIDs)
	require.Equal(t, 1, cache.feedDropped)
}

func TestListPostsUsesFeedCacheOnlyForPlainFeed(t *testing.T) {
	owner := uuid.New()
	store := &fakeStore{count: 2, list: []db.ListPostsRow{
		{ID: 2, Title: "b", UserID: owner, Username: "alice"},
		{ID: 1, Title: "a", UserID: owner, Username: "alice"},
	}}
	cache := newFakeCache()
	svc := NewService(store, cache)
	ctx := context.Background()

	// A miss refills the feed from the database at full depth.
	page, err := svc.ListPosts(ctx, ListPostsParams{Limit: 1})
	require.NoError(t, err)
	require.Equal(t, int64(2), page.TotalCount)
	require.Len(t, page.Posts, 1)
	require.Equal(t, int64(2), page.Posts[0].ID)
	require.Len(t, store.listArgs, 1)
	require.Equal(t, int32(0), store.listArgs[0].PageOffset)
	require.True(t, cache.feedFound)

	// The next plain request is served from the cache.
	page, err = svc.ListPosts(ctx, ListPostsParams{Limit: 1, Offset: 1})
	require.NoError(t, err)
	require.Equal(t, int64(1), page.Posts[0].ID)
	require.Len(t, store.listArgs, 1)

	// Any filter goes to the database.
	_, err = svc.ListPosts(ctx, ListPostsParams{Limit: 1, Search: "a"})
	require.NoError(t, err)
	require.Len(t, store.listArgs, 2)
	require.Equal(t, "a", *store.listArgs[1].Search)
}

func TestListPostsClampsPaging(t *testing.T) {
	store := &fakeStore{}
	svc := NewService(store, newFakeCache())

	_, err := svc.ListPosts(context.Background(), ListPostsParams{Limit: 1000, Offset: -5, Sort: "sideways", CategoryID: 3})
	require.NoError(t, err)
	require.Len(t, store.listArgs, 1)
	arg := store.listArgs[0]
	require.Equal(t, int32(maxPageLimit), arg.PageLimit)
	require.Equal(t, int32(0), arg.PageOffset)
	require.Equal(t, sortNewest, arg.SortOrder)
	require.Equal(t, int64(3), *arg.CategoryID)
}
