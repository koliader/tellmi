package middleware

import (
	"context"
	"sync"
	"time"
)

// blockedEntry caches one account's blocked state.
type blockedEntry struct {
	blocked   bool
	expiresAt time.Time
}

// BlockedChecker reports whether the account behind an access token is
// blocked. It is implemented in the api package over the users gRPC client.
type BlockedChecker interface {
	IsBlocked(ctx context.Context, accessToken string) (bool, error)
}

// blockedCache remembers blocked state for a short window.
//
// The gateway has to answer "is this caller blocked?" on every authenticated
// request, and answering from PostgreSQL each time would add a round trip to
// the hot path. Blocked state changes rarely, so a short TTL is enough: the
// worst case is that a newly blocked account keeps issuing requests for up to
// this long, and because blocking also revokes the account's refresh tokens it
// still cannot obtain new ones.
type blockedCache struct {
	mu      sync.RWMutex
	entries map[string]blockedEntry
	ttl     time.Duration
	now     func() time.Time
}

func newBlockedCache(ttl time.Duration) *blockedCache {
	return &blockedCache{
		entries: make(map[string]blockedEntry),
		ttl:     ttl,
		now:     time.Now,
	}
}

// get returns the cached state for a key, and whether it was still valid.
func (c *blockedCache) get(key string) (blocked bool, ok bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	entry, found := c.entries[key]
	if !found || c.now().After(entry.expiresAt) {
		return false, false
	}
	return entry.blocked, true
}

func (c *blockedCache) set(key string, blocked bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.entries[key] = blockedEntry{
		blocked:   blocked,
		expiresAt: c.now().Add(c.ttl),
	}
}

func (c *blockedCache) invalidate(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.entries, key)
}
