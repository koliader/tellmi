package e2e

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/koliader/tellmi-sdk/model"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
	"github.com/koliader/tellmi-sdk/random"
	"github.com/stretchr/testify/require"
)

func TestRegisterLoginCreatePostsFlow(t *testing.T) {
	clients := newTestClients(t)

	username := fmt.Sprintf("testuser_%d", time.Now().UnixNano())
	password := random.RandomString(10)

	registerTestUser(t, clients.users, username, password)

	token := loginTestUser(t, clients.users, username, password)
	require.NotEmpty(t, token)

	categoryID := ensureTestCategory(t)

	var created *pb.Post
	require.Eventually(t, func() bool {
		res, code, err := clients.posts.CreatePost(context.Background(), model.CreatePostReq{
			Title:       random.RandomString(5),
			Description: random.RandomString(10),
			CategoryID:  categoryID,
		}, authHeaders(token))
		if err != nil || code != nil {
			return false
		}
		created = res
		return true
	}, 10*time.Second, 250*time.Millisecond)

	require.NotNil(t, created)
	require.Equal(t, categoryID, created.GetCategoryId())
	require.NotEmpty(t, created.GetTitle())
	require.NotEmpty(t, created.GetDescription())

	posts, code, err := clients.posts.ListPosts(context.Background(), model.ListPostsReq{Limit: random.RandomInt(3, 5), Offset: 0})
	require.NoError(t, err)
	require.Nil(t, code)

	found := false
	for _, post := range posts.GetPosts() {
		if post.Id == created.Id {
			found = true
			break
		}
	}
	require.True(t, found, "created post should appear in list")
}

func TestUpdateUser(t *testing.T) {
	clients := newTestClients(t)

	username := fmt.Sprintf("user_%v", random.RandomString(5))
	password := random.RandomString(10)
	registerTestUser(t, clients.users, username, password)

	token := loginTestUser(t, clients.users, username, password)
	require.NotEmpty(t, token)

	newUsername := fmt.Sprintf("updated_%v", random.RandomString(5))
	_, code, err := clients.users.UpdateUser(context.Background(), model.UpdateUserReq{
		Username: newUsername,
	}, authHeaders(token))
	require.NoError(t, err)
	require.Nil(t, code)

	loginTestUser(t, clients.users, newUsername, password)
}
