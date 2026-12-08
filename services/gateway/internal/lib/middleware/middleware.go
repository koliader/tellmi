package middleware

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"

	api_error "github.com/koliader/tellmi-gateway/internal/lib/error/api"
	"github.com/koliader/tellmi-sdk/token"
)

// BlockedCacheTTL is how long a blocked-state lookup is reused before the
// gateway asks the users service again.
const BlockedCacheTTL = 30 * time.Second

type Middleware struct {
	tokenMaker token.Maker
	blocked    BlockedChecker
	cache      *blockedCache
}

func NewMiddleware(tokenMaker token.Maker, blocked BlockedChecker) *Middleware {
	return &Middleware{
		tokenMaker: tokenMaker,
		blocked:    blocked,
		cache:      newBlockedCache(BlockedCacheTTL),
	}
}

// blockIfNeeded rejects the request when the caller's account is blocked.
//
// The cache is keyed by user id rather than by access token, so blocking an
// account can drop its entry directly and the very next request is evaluated
// against fresh state. A failure to determine the state is logged and the
// request is allowed: losing the users service should not lock everyone out.
func (m *Middleware) blockIfNeeded(ctx *gin.Context, payload *token.Payload, accessToken string) bool {
	if m.blocked == nil {
		return false
	}

	key := payload.ID.String()

	if isBlocked, ok := m.cache.get(key); ok {
		if isBlocked {
			abortBlocked(ctx)
			return true
		}
		return false
	}

	blocked, err := m.blocked.IsBlocked(ctx.Request.Context(), accessToken)
	if err != nil {
		log.Warn().Err(err).Str("user_id", key).Msg("failed to resolve blocked state, allowing request")
		return false
	}

	m.cache.set(key, blocked)
	if blocked {
		abortBlocked(ctx)
		return true
	}

	return false
}

// InvalidateBlockedCache drops a cached decision for a user, used right after
// a block change so the next request is evaluated against fresh state.
func (m *Middleware) InvalidateBlockedCache(userID string) {
	m.cache.invalidate(userID)
}

func abortBlocked(ctx *gin.Context) {
	ctx.AbortWithStatusJSON(
		http.StatusForbidden,
		api_error.ErrorResponse(fmt.Errorf("this account has been blocked")),
	)
}
