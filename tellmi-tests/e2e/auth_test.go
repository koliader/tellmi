package e2e

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRegisterLoginAndListUsers(t *testing.T) {
	clients := newTestClients(t)

	username := fmt.Sprintf("testuser_%d", time.Now().UnixNano())
	password := "testpass123"

	registerTestUser(t, clients.users, username, password)

	token := loginTestUser(t, clients.users, username, password)
	require.NotEmpty(t, token)

	res, code, err := clients.users.ListUsers(context.Background(), authHeaders(token))
	require.NoError(t, err)
	require.Nil(t, code)
	require.NotEmpty(t, res.Users)

	found := false
	for _, u := range res.Users {
		if u.Username == username {
			found = true
			break
		}
	}
	require.True(t, found, "registered user should appear in list")
}

func TestRegisterLoginCreatePostsFlow(t *testing.T) {
	clients := newTestClients(t)

	username := fmt.Sprintf("testuser_%d", time.Now().UnixNano())
	password := "testpass123"

	registerTestUser(t, clients.users, username, password)

	token := loginTestUser(t, clients.users, username, password)
	require.NotEmpty(t, token)

}
