package middleware

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/koliader/tellmi-gateway/internal/transport/api/apierror"
)

func (m *Middleware) AdminMiddleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		payload, token, err := authHandleFunc(ctx, m.tokenMaker)
		if err != nil {
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, apierror.ErrorResponse(err))
			return
		}
		if payload.Role != "ADMIN" {
			ctx.AbortWithStatusJSON(
				http.StatusUnauthorized,
				apierror.ErrorResponse(fmt.Errorf("no access")),
			)
			return
		}
		if m.blockIfNeeded(ctx, payload, *token) {
			return
		}
		ctx.Set(AuthorizationPayloadKey, token)
		ctx.Next()
	}
}
