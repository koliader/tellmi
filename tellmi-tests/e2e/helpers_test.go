package e2e

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	posts_client "github.com/koliader/tellmi-sdk/clients/posts"
	users_client "github.com/koliader/tellmi-sdk/clients/users"
	"github.com/koliader/tellmi-sdk/model"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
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
	password := "adminpass123"

	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	require.NoError(t, err)

	pool, err := pgxpool.New(context.Background(), testCfg.DBSource)
	require.NoError(t, err)
	defer pool.Close()

	_, err = pool.Exec(context.Background(),
		`INSERT INTO "Users" (role, password, username) VALUES ($1, $2, $3)`,
		"ADMIN", string(hashed), username,
	)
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

func authHeaders(token string) model.AuthHeaders {
	return model.AuthHeaders{Token: fmt.Sprintf("bearer %s", token)}
}
