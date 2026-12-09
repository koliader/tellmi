package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/koliader/tellmi-posts/internal/domain"
	redisclient "github.com/koliader/tellmi-posts/internal/store/redis"
	"github.com/redis/go-redis/v9"
)

// The feed is a single, persistent Redis list holding the newest posts in
// order (index 0 = newest). It has no TTL: entries only change through
// explicit operations below, so the key stays visible in Redis and never
// requires a cache fill on a hot read.
const FeedDepth = 300

// The version suffix lets the cached shape be rotated without flushing
// Redis: entries written by an older PostRow are missing createdAt,
// commentsCount and category.color, so bumping this key retires them.
const feedKey = "posts:feed:v2"

// ErrCacheMiss reports that a key is not in the cache.
var ErrCacheMiss = errors.New("cache miss")

type PostsCache struct {
	redis *redisclient.Client
}

func NewPostsCache(redis *redisclient.Client) *PostsCache {
	return &PostsCache{
		redis: redis,
	}
}

// Keys
//
// Both keys carry the :v2 suffix so the cached shape can be rotated without
// flushing Redis: entries written before PostRow gained createdAt,
// commentsCount and category.color would otherwise be served back with those
// fields missing. Bumping the suffix retires them.

func postByIDKey(id int64) string {
	return fmt.Sprintf("posts:byid:v2:%d", id)
}

// Feed

// GetFeed returns the posts in the feed window [offset, offset+limit).
// total is how many posts the unfiltered feed has in PostgreSQL. The cached
// list is complete when it holds min(total, FeedDepth) entries; found is false
// otherwise, or when a full-depth list does not reach the window, and the
// caller should refill the feed from PostgreSQL.
func (c *PostsCache) GetFeed(
	ctx context.Context,
	limit int,
	offset int,
	total int64,
) ([]*domain.PostRow, bool, error) {
	n, err := c.redis.LLen(ctx, feedKey)
	if err != nil {
		return nil, false, fmt.Errorf("get feed length: %w", err)
	}

	// A list of any other length is missing posts, or has one a write did not
	// account for: treat it as a miss and refill. With fewer than FeedDepth
	// posts the list holds all of them, so any window is served from it.
	if n != min(total, FeedDepth) || (n == FeedDepth && int64(offset+limit) > n) {
		return nil, false, nil
	}

	elements, err := c.redis.LRange(ctx, feedKey, int64(offset), int64(offset+limit-1))
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("get feed window: %w", err)
	}

	posts := make([]*domain.PostRow, 0, len(elements))
	for _, el := range elements {
		var post domain.PostRow
		if err := json.Unmarshal([]byte(el), &post); err != nil {
			return nil, false, fmt.Errorf("unmarshal feed post: %w", err)
		}
		posts = append(posts, &post)
	}

	return posts, true, nil
}

// SetFeed replaces the feed with posts ordered newest-first.
func (c *PostsCache) SetFeed(
	ctx context.Context,
	posts []*domain.PostRow,
) error {
	elements := make([]string, 0, len(posts))
	for _, post := range posts {
		data, err := json.Marshal(post)
		if err != nil {
			return fmt.Errorf("marshal feed post: %w", err)
		}
		elements = append(elements, string(data))
	}

	pipe := c.redis.Pipeline(ctx)
	pipe.Del(ctx, feedKey)
	if len(elements) > 0 {
		values := make([]any, len(elements))
		for i, el := range elements {
			values[i] = el
		}
		pipe.RPush(ctx, feedKey, values...)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("set feed: %w", err)
	}

	return nil
}

// PrependPost atomically pushes a newly created post to the head of the feed
// and trims it back to FeedDepth, so it is immediately visible in the list
// with no delay and no cache invalidation.
func (c *PostsCache) PrependPost(
	ctx context.Context,
	post *domain.PostRow,
) error {
	data, err := json.Marshal(post)
	if err != nil {
		return fmt.Errorf("marshal feed post: %w", err)
	}

	if err := c.redis.LPush(ctx, feedKey, string(data)); err != nil {
		return fmt.Errorf("prepend post to feed: %w", err)
	}

	if err := c.redis.LTrim(ctx, feedKey, 0, FeedDepth-1); err != nil {
		return fmt.Errorf("trim feed: %w", err)
	}

	return nil
}

// DeleteFeed drops the whole feed. Used on edit/delete where the existing
// windowed entries are no longer trustworthy; the next read refills it.
func (c *PostsCache) DeleteFeed(ctx context.Context) error {
	if err := c.redis.Delete(ctx, feedKey); err != nil {
		return fmt.Errorf("delete feed: %w", err)
	}

	return nil
}

// By ID

func (c *PostsCache) GetByID(
	ctx context.Context,
	id int64,
) (*domain.PostRow, error) {
	key := postByIDKey(id)

	data, err := c.redis.Get(ctx, key)
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, ErrCacheMiss
		}

		return nil, fmt.Errorf("get post from cache: %w", err)
	}

	var post domain.PostRow

	if err := json.Unmarshal([]byte(data), &post); err != nil {
		return nil, fmt.Errorf("unmarshal cached post: %w", err)
	}

	return &post, nil
}

func (c *PostsCache) SetByID(
	ctx context.Context,
	post *domain.PostRow,
) error {
	data, err := json.Marshal(post)
	if err != nil {
		return fmt.Errorf("marshal post: %w", err)
	}

	key := postByIDKey(post.ID)

	if err := c.redis.Set(ctx, key, string(data)); err != nil {
		return fmt.Errorf("set post cache: %w", err)
	}

	return nil
}

// DeletePostsAndFeed drops the cached rows of the given posts and the feed in
// a single round trip. Used when one change (a username, a category) reaches
// many posts at once.
func (c *PostsCache) DeletePostsAndFeed(ctx context.Context, ids []int64) error {
	keys := make([]string, 0, len(ids)+1)
	for _, id := range ids {
		keys = append(keys, postByIDKey(id))
	}
	keys = append(keys, feedKey)

	if err := c.redis.Delete(ctx, keys...); err != nil {
		return fmt.Errorf("delete posts cache: %w", err)
	}
	return nil
}

func (c *PostsCache) DeleteByID(
	ctx context.Context,
	id int64,
) error {
	key := postByIDKey(id)

	if err := c.redis.Delete(ctx, key); err != nil {
		return fmt.Errorf("delete post cache: %w", err)
	}

	return nil
}
