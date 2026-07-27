package e2e

import (
	"context"
	"testing"

	"github.com/koliader/tellmi-sdk/model"
	"github.com/stretchr/testify/require"
)

func TestAdminGetUserById(t *testing.T) {
	clients := newTestClients(t)
	admin := createTestAdmin(t)

	token := loginTestUser(t, clients.users, admin.Username, admin.Password)
	require.NotEmpty(t, token)

	listRes, code, err := clients.users.ListUsers(context.Background(), authHeaders(token))
	require.NoError(t, err)
	require.Nil(t, code)
	require.NotEmpty(t, listRes.Users)

	target := listRes.Users[0]
	res, code, err := clients.users.GetUserById(context.Background(), &model.IDReq{ID: target.Id}, authHeaders(token))
	require.NoError(t, err)
	require.Nil(t, code)
	require.Equal(t, target.Username, res.User.Username)
}
