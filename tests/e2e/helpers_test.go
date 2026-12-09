package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/alexedwards/argon2id"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	posts_client "github.com/koliader/tellmi-sdk/clients/posts"
	users_client "github.com/koliader/tellmi-sdk/clients/users"
	"github.com/koliader/tellmi-sdk/model"
	"github.com/koliader/tellmi-sdk/rabbitmq"
	"github.com/koliader/tellmi-sdk/random"
	"github.com/stretchr/testify/require"
)

type testClients struct {
	users *users_client.Client
	posts *posts_client.Client
}

func newTestClients(t *testing.T) *testClients {
	t.Helper()
	return &testClients{
		users: users_client.NewClient(testCfg.UsersServiceAddress),
		posts: posts_client.NewClient(testCfg.PostsServiceAddress),
	}
}

func createTestAdmin(t *testing.T) struct{ Username, Password string } {
	t.Helper()

	username := fmt.Sprintf("admin_%d", time.Now().UnixNano())
	password := random.RandomString(20)

	hashed, err := argon2id.CreateHash(password, argon2id.DefaultParams)
	require.NoError(t, err)

	pool, err := pgxpool.New(context.Background(), testCfg.DBSource)
	require.NoError(t, err)
	defer pool.Close()

	var adminID uuid.UUID
	err = pool.QueryRow(context.Background(),
		`INSERT INTO users (role, password, username) VALUES ($1, $2, $3) RETURNING id`,
		"ADMIN", hashed, username,
	).Scan(&adminID)
	require.NoError(t, err)

	rbmClient, err := rabbitmq.NewClient(testCfg.RbmURL)
	require.NoError(t, err)
	defer func() { _ = rbmClient.Close() }()

	msg := rabbitmq.UserCreated{ID: adminID, Username: username}
	msgBody, err := json.Marshal(msg)
	require.NoError(t, err)
	err = rbmClient.SendMessage(context.Background(), rabbitmq.UserCreatedQueue, msgBody)
	require.NoError(t, err)

	return struct{ Username, Password string }{username, password}
}

func registerTestUser(t *testing.T, c *users_client.Client, username, password string) {
	t.Helper()
	_, code, err := c.Register(context.Background(), model.RegisterReq{
		Username: username,
		Password: password,
	})
	require.NoError(t, err)
	require.Nil(t, code)
}

func loginTestUser(t *testing.T, c *users_client.Client, username, password string) string {
	t.Helper()
	res, code, err := c.Login(context.Background(), model.LoginReq{
		Username: username,
		Password: password,
	})
	require.NoError(t, err)
	require.Nil(t, code)
	return res.AccessToken
}

func createTestCategory(t *testing.T, c *posts_client.Client, token string) int64 {
	t.Helper()
	category, code, err := c.CreateCategory(context.Background(), model.CreateCategoryReq{Name: random.RandomString(5)}, authHeaders(token))
	require.NoError(t, err)
	require.Nil(t, code)

	return category.Id
}

var (
	testCategoryOnce sync.Once
	testCategoryID   int64
	testCategoryErr  error
)

func ensureTestCategory(t *testing.T) int64 {
	t.Helper()
	testCategoryOnce.Do(func() {
		clients := newTestClients(t)
		admin := createTestAdmin(t)
		token := loginTestUser(t, clients.users, admin.Username, admin.Password)
		testCategoryID = createTestCategory(t, clients.posts, token)
	})
	require.NoError(t, testCategoryErr)
	require.NotZero(t, testCategoryID)
	return testCategoryID
}

func authHeaders(token string) model.AuthHeaders {
	return model.AuthHeaders{Token: token}
}
