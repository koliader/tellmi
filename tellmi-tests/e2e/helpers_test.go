package e2e

import (
	"context"
	"fmt"
	"testing"

	users_client "github.com/koliader/tellmi-tests/internal/clients/users"
	"github.com/koliader/tellmi-tests/internal/domain/model"
	"github.com/stretchr/testify/require"
)

type testClients struct {
	users *users_client.Client
}

func newTestClients(t *testing.T) *testClients {
	t.Helper()
	return &testClients{
		users: users_client.NewClient(testCfg),
	}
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
