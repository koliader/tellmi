package users_service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	apperr "github.com/koliader/tellmi-sdk/errors"
	"github.com/koliader/tellmi-sdk/token"
	"github.com/koliader/tellmi-users/internal/service/password"
	db "github.com/koliader/tellmi-users/internal/store/db/sqlc"
)

// fakeStore keeps users in memory. Paths that write through ExecTx need real
// queries and are covered by the integration tests instead.
type fakeStore struct {
	users map[uuid.UUID]db.User
	err   error // returned by every read when set
}

func newFakeStore(users ...db.User) *fakeStore {
	s := &fakeStore{users: map[uuid.UUID]db.User{}}
	for _, u := range users {
		s.users[u.ID] = u
	}
	return s
}

func (s *fakeStore) ExecTx(context.Context, func(q *db.Queries) error) error {
	return errors.New("ExecTx is not faked")
}

func (s *fakeStore) GetUserByUsername(_ context.Context, username string) (db.User, error) {
	if s.err != nil {
		return db.User{}, s.err
	}
	for _, u := range s.users {
		if u.Username == username {
			return u, nil
		}
	}
	return db.User{}, pgx.ErrNoRows
}

func (s *fakeStore) GetUserById(_ context.Context, id uuid.UUID) (db.User, error) {
	if s.err != nil {
		return db.User{}, s.err
	}
	u, ok := s.users[id]
	if !ok {
		return db.User{}, pgx.ErrNoRows
	}
	return u, nil
}

func (s *fakeStore) ListUsers(context.Context) ([]db.User, error) {
	if s.err != nil {
		return nil, s.err
	}
	out := make([]db.User, 0, len(s.users))
	for _, u := range s.users {
		out = append(out, u)
	}
	return out, nil
}

func (s *fakeStore) GetUserAvatar(ctx context.Context, id uuid.UUID) (db.GetUserAvatarRow, error) {
	u, err := s.GetUserById(ctx, id)
	if err != nil {
		return db.GetUserAvatarRow{}, err
	}
	return db.GetUserAvatarRow{Avatar: u.Avatar, AvatarUpdatedAt: u.AvatarUpdatedAt}, nil
}

func (s *fakeStore) GetRefreshToken(context.Context, string) (db.RefreshToken, error) {
	return db.RefreshToken{}, pgx.ErrNoRows
}

func (s *fakeStore) DeleteRefreshToken(context.Context, string) error { return nil }

func newTestService(t *testing.T, store Store) *Service {
	t.Helper()
	maker, err := token.NewJWTMaker("test-signing-key-0123456789abcdef")
	require.NoError(t, err)
	svc, err := NewService(maker, time.Minute, time.Hour, store)
	require.NoError(t, err)
	return svc
}

func testUser(t *testing.T, username, plain string) db.User {
	t.Helper()
	hash, err := password.HashPassword(context.Background(), plain)
	require.NoError(t, err)
	return db.User{ID: uuid.New(), Role: "USER", Username: username, Password: hash, CreatedAt: time.Now()}
}

func requireAppErr(t *testing.T, err error, code apperr.Code, msg string) {
	t.Helper()
	e, ok := apperr.As(err)
	require.True(t, ok, "want *apperr.Error, got %v", err)
	require.Equal(t, code, e.Code)
	require.Equal(t, msg, e.Message)
}

func TestLoginRejections(t *testing.T) {
	alice := testUser(t, "alice", "right")
	blocked := testUser(t, "bob", "right")
	blocked.IsBlocked = true
	svc := newTestService(t, newFakeStore(alice, blocked))
	ctx := context.Background()

	_, err := svc.Login(ctx, "alice", "wrong")
	requireAppErr(t, err, apperr.Unauthenticated, "authentication error: invalid login or password")

	_, err = svc.Login(ctx, "nobody", "right")
	requireAppErr(t, err, apperr.Unauthenticated, "authentication error: invalid login or password")

	_, err = svc.Login(ctx, "bob", "right")
	requireAppErr(t, err, apperr.PermissionDenied, "this account has been blocked")
}

func TestLoginStoreFailure(t *testing.T) {
	store := newFakeStore()
	store.err = errors.New("db down")
	_, err := newTestService(t, store).Login(context.Background(), "alice", "x")
	requireAppErr(t, err, apperr.Internal, "error to get user: %v: db down")
}

func TestRefreshInvalidToken(t *testing.T) {
	_, err := newTestService(t, newFakeStore()).Refresh(context.Background(), "garbage")
	requireAppErr(t, err, apperr.Unauthenticated, "authentication error: invalid refresh token")
}

func TestGetPublicProfile(t *testing.T) {
	alice := testUser(t, "alice", "x")
	bio := "hello"
	alice.Bio = &bio
	alice.Avatar = []byte{1}
	at := time.UnixMilli(1700000000000)
	alice.AvatarUpdatedAt = pgtype.Timestamptz{Time: at, Valid: true}
	svc := newTestService(t, newFakeStore(alice))
	ctx := context.Background()

	profile, err := svc.GetPublicProfile(ctx, alice.ID.String())
	require.NoError(t, err)
	require.Equal(t, &PublicProfile{
		ID: alice.ID, Username: "alice", Bio: "hello", CreatedAt: alice.CreatedAt,
		HasAvatar: true, AvatarUpdatedAt: &at,
	}, profile)

	_, err = svc.GetPublicProfile(ctx, "zzz")
	requireAppErr(t, err, apperr.InvalidArgument, "invalid UUID")

	_, err = svc.GetPublicProfile(ctx, uuid.NewString())
	requireAppErr(t, err, apperr.NotFound, "user not found")
}

func TestGetUserAvatar(t *testing.T) {
	alice := testUser(t, "alice", "x")
	svc := newTestService(t, newFakeStore(alice))
	ctx := context.Background()

	avatar, err := svc.GetUserAvatar(ctx, alice.ID.String())
	require.NoError(t, err)
	require.Equal(t, &Avatar{}, avatar)

	_, err = svc.GetUserAvatar(ctx, "zzz")
	requireAppErr(t, err, apperr.InvalidArgument, "invalid user id")

	_, err = svc.GetUserAvatar(ctx, uuid.NewString())
	requireAppErr(t, err, apperr.NotFound, "user not found")
}

func TestUpdateUserValidation(t *testing.T) {
	alice := testUser(t, "alice", "x")
	svc := newTestService(t, newFakeStore(alice))
	ctx := context.Background()
	payload := &token.Payload{ID: alice.ID}

	_, err := svc.UpdateUser(ctx, UpdateProfileParams{Username: "  a  "}, payload)
	requireAppErr(t, err, apperr.InvalidArgument, "username must be between 3 and 32 characters")

	// Counted in characters, not bytes: 500 emoji are within the limit.
	_, err = svc.UpdateUser(ctx, UpdateProfileParams{Username: "alice", Bio: strings.Repeat("🙂", 501)}, payload)
	requireAppErr(t, err, apperr.InvalidArgument, "bio must be at most %d characters: 500")

	_, err = svc.UpdateUser(ctx, UpdateProfileParams{Username: "alice"}, &token.Payload{ID: uuid.New()})
	requireAppErr(t, err, apperr.NotFound, "user not found")
}

func TestSetUserAvatarValidation(t *testing.T) {
	svc := newTestService(t, newFakeStore())
	ctx := context.Background()
	payload := &token.Payload{ID: uuid.New()}

	_, err := svc.SetUserAvatar(ctx, []byte("tiny"), payload)
	requireAppErr(t, err, apperr.InvalidArgument, "avatar image is empty or truncated")

	_, err = svc.SetUserAvatar(ctx, make([]byte, maxAvatarBytes+1), payload)
	requireAppErr(t, err, apperr.InvalidArgument, "avatar must be smaller than %d KB: 512")

	_, err = svc.SetUserAvatar(ctx, []byte(strings.Repeat("x", 200)), payload)
	requireAppErr(t, err, apperr.InvalidArgument, "avatar must be a PNG, JPEG, GIF or WebP image")
}

func TestSetUserBlockedValidation(t *testing.T) {
	svc := newTestService(t, newFakeStore())
	ctx := context.Background()
	admin := &token.Payload{ID: uuid.New(), Role: "ADMIN"}

	_, err := svc.SetUserBlocked(ctx, "zzz", true, admin)
	requireAppErr(t, err, apperr.InvalidArgument, "invalid user id")

	_, err = svc.SetUserBlocked(ctx, admin.ID.String(), true, admin)
	requireAppErr(t, err, apperr.InvalidArgument, "you cannot block your own account")
}

func TestGetMeMissingUser(t *testing.T) {
	_, err := newTestService(t, newFakeStore()).GetMe(context.Background(), &token.Payload{ID: uuid.New()})
	requireAppErr(t, err, apperr.Unauthenticated, "authentication error: user not found")
}
