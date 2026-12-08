package e2e

import (
	"context"
	"testing"

	"github.com/koliader/tellmi-sdk/model"
	"github.com/koliader/tellmi-sdk/random"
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

func TestRegisterLoginAndListUsers(t *testing.T) {
	clients := newTestClients(t)
	admin := createTestAdmin(t)

	token := loginTestUser(t, clients.users, admin.Username, admin.Password)
	require.NotEmpty(t, token)

	res, code, err := clients.users.ListUsers(context.Background(), authHeaders(token))
	require.NoError(t, err)
	require.Nil(t, code)
	require.NotEmpty(t, res.Users)

	found := false
	for _, u := range res.Users {
		if u.Username == admin.Username {
			found = true
			break
		}
	}
	require.True(t, found, "registered user should appear in list")
}

func TestAdminCreatePostFlow(t *testing.T) {
	clients := newTestClients(t)
	admin := createTestAdmin(t)

	token := loginTestUser(t, clients.users, admin.Username, admin.Password)
	require.NotEmpty(t, token)

	res, code, err := clients.posts.CreateCategory(context.Background(), model.CreateCategoryReq{Name: random.RandomString(10)}, authHeaders(token))
	require.NoError(t, err)
	require.Nil(t, code)
	require.NotEmpty(t, res)

	req := model.CreatePostReq{Title: random.RandomString(5), Description: random.RandomString(10), CategoryID: res.Id}
	post_res, code, err := clients.posts.CreatePost(context.Background(), req, authHeaders(token))
	require.NoError(t, err)
	require.Nil(t, code)
	require.NotEmpty(t, res)
	require.Equal(t, res.Id, post_res.GetCategoryId())

	posts, code, err := clients.posts.ListPosts(context.Background(), model.ListPostsReq{Limit: random.RandomInt(3, 5), Offset: 0})
	require.NoError(t, err)
	require.Nil(t, code)
	require.NotEmpty(t, posts.GetPosts())

	found := false
	for _, post := range posts.GetPosts() {
		if post.Id == post_res.Id {
			found = true
			break
		}
	}
	require.True(t, found)
}
