package db_tests

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/koliader/tellmi-sdk/random"
	"github.com/koliader/tellmi-users/internal/service/password"
	db "github.com/koliader/tellmi-users/internal/store/db/sqlc"
	"github.com/stretchr/testify/require"
)

// Local to the test package: the service has one of these, but it is unexported
// in a different package and duplicating a one-liner beats exporting it.
func stringPtr(s string) *string {
	return &s
}

func createRandomUser(t *testing.T) db.User {
	t.Helper()

	hashedPassword, err := password.HashPassword(context.Background(), random.RandomString(8))
	require.NoError(t, err)

	user, err := testStore.CreateUser(context.Background(), db.CreateUserParams{
		Password: hashedPassword,
		Username: random.RandomString(10),
	})
	require.NoError(t, err)
	require.NotEmpty(t, user)

	require.NotEmpty(t, user.ID)
	require.Equal(t, hashedPassword, user.Password)
	require.Equal(t, false, user.IsBlocked)
	require.Equal(t, "USER", user.Role)

	return user
}

func TestCreateUser(t *testing.T) {
	createRandomUser(t)
}

func TestCreateUserDuplicateUsername(t *testing.T) {
	user := createRandomUser(t)

	hashedPassword, err := password.HashPassword(context.Background(), random.RandomString(8))
	require.NoError(t, err)

	_, err = testStore.CreateUser(context.Background(), db.CreateUserParams{
		Password: hashedPassword,
		Username: user.Username,
	})
	require.Error(t, err)
}

func TestGetUserById(t *testing.T) {
	created := createRandomUser(t)

	fetched, err := testStore.GetUserById(context.Background(), created.ID)
	require.NoError(t, err)
	require.NotEmpty(t, fetched)

	require.Equal(t, created.ID, fetched.ID)
	require.Equal(t, created.Username, fetched.Username)
	require.Equal(t, created.Password, fetched.Password)
	require.Equal(t, created.Role, fetched.Role)
	require.Equal(t, created.IsBlocked, fetched.IsBlocked)
}

func TestGetUserByIdNotFound(t *testing.T) {
	_, err := testStore.GetUserById(context.Background(), uuid.New())
	require.Error(t, err)
}

func TestGetUserByUsername(t *testing.T) {
	created := createRandomUser(t)

	fetched, err := testStore.GetUserByUsername(context.Background(), created.Username)
	require.NoError(t, err)
	require.NotEmpty(t, fetched)

	require.Equal(t, created.ID, fetched.ID)
	require.Equal(t, created.Username, fetched.Username)
	require.Equal(t, created.Password, fetched.Password)
	require.Equal(t, created.Role, fetched.Role)
	require.Equal(t, created.IsBlocked, fetched.IsBlocked)
}

func TestGetUserByUsernameNotFound(t *testing.T) {
	_, err := testStore.GetUserByUsername(context.Background(), "nonexistent_user")
	require.Error(t, err)
}

func TestListUsers(t *testing.T) {
	for range 3 {
		createRandomUser(t)
	}

	users, err := testStore.ListUsers(context.Background())
	require.NoError(t, err)
	require.NotEmpty(t, users)
	require.GreaterOrEqual(t, len(users), 3)
}

func TestUpdateUser(t *testing.T) {
	created := createRandomUser(t)

	newUsername := random.RandomString(10)
	email := "renamed-" + random.RandomString(8) + "@example.com"
	updated, err := testStore.UpdateUserProfile(context.Background(), db.UpdateUserProfileParams{
		ID:       created.ID,
		Username: newUsername,
		Email:    &email,
		Bio:      stringPtr("a bio written by the store test"),
	})
	require.NoError(t, err)
	require.NotEmpty(t, updated)

	require.Equal(t, created.ID, updated.ID)
	require.Equal(t, newUsername, updated.Username)
	require.Equal(t, created.Password, updated.Password)
	require.Equal(t, created.Role, updated.Role)
	require.Equal(t, created.IsBlocked, updated.IsBlocked)

	// The new fields round-trip, which is the part that matters: UpdateUserProfile
	// is the statement the profile form depends on.
	require.NotNil(t, updated.Email)
	require.Equal(t, email, *updated.Email)
	require.NotNil(t, updated.Bio)
	require.Equal(t, "a bio written by the store test", *updated.Bio)
}

// Clearing a field must store NULL rather than an empty string. users_email_key
// is a partial unique index over every non-NULL value, so an empty string would
// make the second member to clear their email collide with the first on a value
// neither of them can see.
func TestUpdateUserProfileClearsToNull(t *testing.T) {
	created := createRandomUser(t)

	email := "clear-" + random.RandomString(8) + "@example.com"
	_, err := testStore.UpdateUserProfile(context.Background(), db.UpdateUserProfileParams{
		ID:       created.ID,
		Username: created.Username,
		Email:    &email,
		Bio:      stringPtr("about to be cleared"),
	})
	require.NoError(t, err)

	updated, err := testStore.UpdateUserProfile(context.Background(), db.UpdateUserProfileParams{
		ID:       created.ID,
		Username: created.Username,
		Email:    nil,
		Bio:      nil,
	})
	require.NoError(t, err)
	require.Nil(t, updated.Email)
	require.Nil(t, updated.Bio)
}

// The avatar write path, including that a cleared avatar takes its timestamp
// with it. Leaving the timestamp behind would let a later upload collide with an
// ETag a client had already cached, and the client would be served the removed
// image.
func TestUserAvatarLifecycle(t *testing.T) {
	created := createRandomUser(t)
	ctx := context.Background()

	// A real 1x1 PNG: 67 bytes, and the smallest thing http.DetectContentType
	// will recognise as an image.
	png := []byte{
		0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 'I', 'H', 'D', 'R',
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89, 0x00, 0x00, 0x00, 0x0a, 'I', 'D', 'A',
		'T', 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00,
		0x00, 0x00, 0x00, 'I', 'E', 'N', 'D', 0xae,
		0x42, 0x60, 0x82,
	}

	// No avatar yet: one row, NULL columns. This is what tells the serving path
	// "exists but has no picture" apart from "no such user".
	row, err := testStore.GetUserAvatar(ctx, created.ID)
	require.NoError(t, err)
	require.Nil(t, row.Avatar)
	require.False(t, row.AvatarUpdatedAt.Valid)

	set, err := testStore.SetUserAvatar(ctx, db.SetUserAvatarParams{ID: created.ID, Avatar: png})
	require.NoError(t, err)
	require.NotNil(t, set.Avatar)
	require.Equal(t, png, set.Avatar)
	require.True(t, set.AvatarUpdatedAt.Valid)

	row, err = testStore.GetUserAvatar(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, png, row.Avatar)
	require.True(t, row.AvatarUpdatedAt.Valid)

	removed, err := testStore.RemoveUserAvatar(ctx, created.ID)
	require.NoError(t, err)
	require.Nil(t, removed.Avatar)
	require.False(t, removed.AvatarUpdatedAt.Valid)
}

func TestGetUserAvatarNotFound(t *testing.T) {
	_, err := testStore.GetUserAvatar(context.Background(), uuid.New())
	require.ErrorIs(t, err, pgx.ErrNoRows)
}

func TestUpdateUserNotFound(t *testing.T) {
	_, err := testStore.UpdateUserProfile(context.Background(), db.UpdateUserProfileParams{
		ID:       uuid.New(),
		Username: random.RandomString(10),
	})
	require.Error(t, err)
}
