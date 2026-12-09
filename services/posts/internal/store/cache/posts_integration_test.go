package cache

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/koliader/tellmi-posts/internal/domain"
	redisclient "github.com/koliader/tellmi-posts/internal/store/redis"
)

// Runs against a real Redis: set REDIS_URL (for example localhost:6379 from
// `make run`). Uses logical database 15 so the stack's own keys are untouched.
func newTestCache(t *testing.T) *PostsCache {
	t.Helper()
	addr := os.Getenv("REDIS_URL")
	if addr == "" {
		t.Skip("REDIS_URL is not set; skipping Redis integration test")
	}
	ctx := context.Background()
	client := redisclient.New(ctx, redisclient.Config{Addr: addr, DB: 15})
	t.Cleanup(func() { _ = client.Close() })
	c := NewPostsCache(client)
	require.NoError(t, c.DeleteFeed(ctx))
	return c
}

func rows(ids ...int64) []*domain.PostRow {
	out := make([]*domain.PostRow, 0, len(ids))
	for _, id := range ids {
		out = append(out, &domain.PostRow{ID: id})
	}
	return out
}

func ids(posts []*domain.PostRow) []int64 {
	out := make([]int64, 0, len(posts))
	for _, p := range posts {
		out = append(out, p.ID)
	}
	return out
}

func TestSmallFeedIsServedFromCache(t *testing.T) {
	ctx := context.Background()
	c := newTestCache(t)
	require.NoError(t, c.SetFeed(ctx, rows(3, 2, 1)))

	got, found, err := c.GetFeed(ctx, 2, 0, 3)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, []int64{3, 2}, ids(got))

	// past the end of a complete list: what PostgreSQL would return
	got, found, err = c.GetFeed(ctx, 5, 2, 3)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, []int64{1}, ids(got))

	got, found, err = c.GetFeed(ctx, 5, 10, 3)
	require.NoError(t, err)
	require.True(t, found)
	require.Empty(t, got)
}

func TestFeedOutOfStepWithDatabaseIsAMiss(t *testing.T) {
	ctx := context.Background()
	c := newTestCache(t)
	require.NoError(t, c.SetFeed(ctx, rows(3, 2, 1)))

	for _, total := range []int64{2, 4} {
		_, found, err := c.GetFeed(ctx, 2, 0, total)
		require.NoError(t, err)
		require.False(t, found, "total %d", total)
	}
}

func TestMissingFeedIsAMissUnlessThereAreNoPosts(t *testing.T) {
	ctx := context.Background()
	c := newTestCache(t)

	_, found, err := c.GetFeed(ctx, 10, 0, 1)
	require.NoError(t, err)
	require.False(t, found)

	got, found, err := c.GetFeed(ctx, 10, 0, 0)
	require.NoError(t, err)
	require.True(t, found)
	require.Empty(t, got)
}

func TestFullDepthFeed(t *testing.T) {
	ctx := context.Background()
	c := newTestCache(t)
	all := make([]int64, 0, FeedDepth)
	for id := int64(FeedDepth); id > 0; id-- {
		all = append(all, id)
	}
	require.NoError(t, c.SetFeed(ctx, rows(all...)))

	got, found, err := c.GetFeed(ctx, 10, 0, 1000)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, all[:10], ids(got))

	_, found, err = c.GetFeed(ctx, 20, FeedDepth-10, 1000)
	require.NoError(t, err)
	require.False(t, found, "a window past FeedDepth is not in the cache")
}

func TestDeletePostsAndFeed(t *testing.T) {
	ctx := context.Background()
	c := newTestCache(t)
	require.NoError(t, c.SetFeed(ctx, rows(2, 1)))
	for _, p := range rows(1, 2, 3) {
		require.NoError(t, c.SetByID(ctx, p))
	}

	require.NoError(t, c.DeletePostsAndFeed(ctx, []int64{1, 2}))

	_, found, err := c.GetFeed(ctx, 2, 0, 2)
	require.NoError(t, err)
	require.False(t, found)
	for _, id := range []int64{1, 2} {
		_, err := c.GetByID(ctx, id)
		require.ErrorIs(t, err, ErrCacheMiss)
	}
	kept, err := c.GetByID(ctx, 3)
	require.NoError(t, err)
	require.Equal(t, int64(3), kept.ID)
	require.NoError(t, c.DeleteByID(ctx, 3))
}
