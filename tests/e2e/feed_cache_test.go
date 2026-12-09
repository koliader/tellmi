package e2e

import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/koliader/tellmi-sdk/model"
	"github.com/koliader/tellmi-sdk/proto/pb"
	"github.com/koliader/tellmi-sdk/random"
	"github.com/stretchr/testify/require"
)

// The feed is cached in Redis and each entry carries commentsCount, so a
// comment has to drop the cached feed, not only the post's own entry.
func TestFeedCommentsCountFollowsComments(t *testing.T) {
	clients := newTestClients(t)
	ctx := context.Background()

	username := fmt.Sprintf("feed_%d", time.Now().UnixNano())
	password := random.RandomString(10)
	registerTestUser(t, clients.users, username, password)
	token := loginTestUser(t, clients.users, username, password)
	categoryID := ensureTestCategory(t)

	var post *pb.Post
	require.Eventually(t, func() bool {
		res, code, err := clients.posts.CreatePost(ctx, model.CreatePostReq{
			Title:       random.RandomString(5),
			Description: random.RandomString(10),
			CategoryID:  categoryID,
		}, authHeaders(token))
		if err != nil || code != nil {
			return false
		}
		post = res
		return true
	}, 10*time.Second, 250*time.Millisecond)

	feedCount := func() int64 {
		t.Helper()
		res, code, err := clients.posts.ListPosts(ctx, model.ListPostsReq{Limit: 50, Offset: 0})
		require.NoError(t, err)
		require.Nil(t, code)
		for _, p := range res.GetPosts() {
			if p.GetId() == post.GetId() {
				return p.GetCommentsCount()
			}
		}
		t.Fatalf("post %d not in the first page of the feed", post.GetId())
		return -1
	}
	// the first read fills the cache, the second is served from it
	require.Equal(t, int64(0), feedCount())
	require.Equal(t, int64(0), feedCount())

	comment, code, err := clients.posts.CreateComment(ctx, model.CreateCommentReq{
		Comment: "hi",
		PostID:  post.GetId(),
	}, authHeaders(token))
	require.NoError(t, err)
	require.Nil(t, code)
	require.Equal(t, int64(1), feedCount())
	require.Equal(t, int64(1), feedCount())

	_, code, err = clients.posts.DeleteComment(ctx, &model.IDReq{ID: strconv.FormatInt(comment.GetId(), 10)}, authHeaders(token))
	require.NoError(t, err)
	require.Nil(t, code)
	require.Equal(t, int64(0), feedCount())
}
