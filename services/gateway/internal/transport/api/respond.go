package api

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"

	"github.com/koliader/tellmi-gateway/internal/transport/api/apierror"
	"github.com/koliader/tellmi-gateway/internal/transport/api/middleware"
	"github.com/koliader/tellmi-sdk/model"
)

// The helpers every handler answers through, so a failure is reported the
// same way on every route.

// badRequest reports a request that failed binding or validation.
func badRequest(ctx *gin.Context, err error) {
	ctx.JSON(http.StatusBadRequest, apierror.ErrorInvalidArguments(err))
}

// fail reports an error from a backend call, its gRPC code mapped to HTTP.
func fail(ctx *gin.Context, code *codes.Code, err error) {
	ctx.JSON(apierror.ErrorCode(code), apierror.ErrorResponse(err))
}

// authHeaders forwards the caller's token, set by the auth middleware.
func authHeaders(ctx *gin.Context) model.AuthHeaders {
	token := ctx.MustGet(middleware.AuthorizationPayloadKey).(*string)
	return model.AuthHeaders{Token: *token}
}

// requestTimeout bounds every request, backend calls included. The router
// reads deadlines from the request context (ContextWithFallback).
func requestTimeout(d time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), d)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}
