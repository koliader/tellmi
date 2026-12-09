package comments_service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	apperr "github.com/koliader/tellmi-sdk/errors"
	errdb "github.com/koliader/tellmi-sdk/errors/db"
	"github.com/koliader/tellmi-sdk/token"
)

type fakeStore struct {
	comments  map[int64]db.Comment
	createErr error
	deleted   []int64
	edited    []db.EditCommentParams
	listArgs  []db.ListCommentsByUserParams
}

func (s *fakeStore) CountCommentsByUser(context.Context, pgtype.UUID) (int64, error) {
	return 42, nil
}

func (s *fakeStore) CreateComment(_ context.Context, arg db.CreateCommentParams) (db.Comment, error) {
	if s.createErr != nil {
		return db.Comment{}, s.createErr
	}
	return db.Comment{ID: 1, Comment: arg.Comment, PostID: arg.PostID, UserID: arg.UserID}, nil
}

func (s *fakeStore) DeleteComment(_ context.Context, id int64) error {
	s.deleted = append(s.deleted, id)
	return nil
}

func (s *fakeStore) EditComment(_ context.Context, arg db.EditCommentParams) (db.Comment, error) {
	s.edited = append(s.edited, arg)
	c := s.comments[arg.ID]
	c.Comment = arg.NewComment
	return c, nil
}

func (s *fakeStore) GetComment(_ context.Context, id int64) (db.Comment, error) {
	c, ok := s.comments[id]
	if !ok {
		return db.Comment{}, pgx.ErrNoRows
	}
	return c, nil
}

func (s *fakeStore) ListCommentsByPost(context.Context, int64) ([]db.ListCommentsByPostRow, error) {
	return nil, nil
}

func (s *fakeStore) ListCommentsByUser(_ context.Context, arg db.ListCommentsByUserParams) ([]db.ListCommentsByUserRow, error) {
	s.listArgs = append(s.listArgs, arg)
	return nil, nil
}

type fakeCache struct{ dropped [][]int64 }

func (c *fakeCache) DeletePostsAndFeed(_ context.Context, ids []int64) error {
	c.dropped = append(c.dropped, ids)
	return nil
}

func requireAppErr(t *testing.T, err error, code apperr.Code) {
	t.Helper()
	e, ok := apperr.As(err)
	require.True(t, ok, "want *apperr.Error, got %v", err)
	require.Equal(t, code, e.Code)
}

func setup(owner uuid.UUID) (*Service, *fakeStore, *fakeCache) {
	store := &fakeStore{comments: map[int64]db.Comment{
		5: {ID: 5, Comment: "hi", PostID: 9, UserID: owner},
	}}
	cache := &fakeCache{}
	return NewService(store, cache), store, cache
}

func payload(id uuid.UUID, role string) *token.Payload {
	return &token.Payload{ID: id, Role: role}
}

func TestCreateCommentInvalidatesPost(t *testing.T) {
	user := uuid.New()
	svc, _, cache := setup(user)

	c, err := svc.CreateComment(context.Background(), 9, "text", payload(user, "USER"))
	require.NoError(t, err)
	require.Equal(t, user, c.UserID)
	require.Equal(t, [][]int64{{9}}, cache.dropped)
}

func TestCreateCommentOnMissingPostIsNotFound(t *testing.T) {
	svc, store, cache := setup(uuid.New())
	store.createErr = &pgconn.PgError{Code: errdb.ForeignKeyViolation}

	_, err := svc.CreateComment(context.Background(), 404, "text", payload(uuid.New(), "USER"))
	requireAppErr(t, err, apperr.NotFound)
	require.Empty(t, cache.dropped)
}

func TestEditCommentPermissions(t *testing.T) {
	owner := uuid.New()
	ctx := context.Background()

	svc, store, _ := setup(owner)
	_, err := svc.EditComment(ctx, 5, "new", payload(uuid.New(), "USER"))
	requireAppErr(t, err, apperr.PermissionDenied)
	require.Empty(t, store.edited)

	c, err := svc.EditComment(ctx, 5, "new", payload(owner, "USER"))
	require.NoError(t, err)
	require.Equal(t, "new", c.Comment)

	_, err = svc.EditComment(ctx, 5, "admin", payload(uuid.New(), token.RoleAdmin))
	require.NoError(t, err)

	_, err = svc.EditComment(ctx, 6, "new", payload(owner, "USER"))
	requireAppErr(t, err, apperr.NotFound)
}

func TestDeleteCommentPermissionsAndInvalidation(t *testing.T) {
	owner := uuid.New()
	ctx := context.Background()

	svc, store, cache := setup(owner)
	err := svc.DeleteComment(ctx, 5, payload(uuid.New(), "USER"))
	requireAppErr(t, err, apperr.PermissionDenied)
	require.Empty(t, store.deleted)
	require.Empty(t, cache.dropped)

	require.NoError(t, svc.DeleteComment(ctx, 5, payload(owner, "USER")))
	require.Equal(t, []int64{5}, store.deleted)
	// The comment's post, not the comment id, is what gets invalidated.
	require.Equal(t, [][]int64{{9}}, cache.dropped)

	err = svc.DeleteComment(ctx, 6, payload(owner, "USER"))
	requireAppErr(t, err, apperr.NotFound)
}

func TestListCommentsByUserPaging(t *testing.T) {
	ctx := context.Background()
	user := uuid.New()
	svc, store, _ := setup(user)

	_, _, err := svc.ListCommentsByUser(ctx, ListCommentsByUserParams{UserID: "nope"})
	requireAppErr(t, err, apperr.InvalidArgument)

	_, total, err := svc.ListCommentsByUser(ctx, ListCommentsByUserParams{UserID: user.String(), Limit: 0, Offset: -3})
	require.NoError(t, err)
	require.EqualValues(t, 42, total)

	_, _, err = svc.ListCommentsByUser(ctx, ListCommentsByUserParams{UserID: user.String(), Limit: 1000, Offset: 10})
	require.NoError(t, err)

	require.Len(t, store.listArgs, 2)
	require.EqualValues(t, defaultPageLimit, store.listArgs[0].PageLimit)
	require.EqualValues(t, 0, store.listArgs[0].PageOffset)
	require.EqualValues(t, maxPageLimit, store.listArgs[1].PageLimit)
	require.EqualValues(t, 10, store.listArgs[1].PageOffset)
	require.Equal(t, pgtype.UUID{Bytes: user, Valid: true}, store.listArgs[1].UserID)
}
