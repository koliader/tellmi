package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	api_error "github.com/koliader/tellmi-gateway/internal/lib/error/api"
	"github.com/koliader/tellmi-gateway/internal/lib/middleware"
	"github.com/koliader/tellmi-sdk/model"
)

func (s *Server) register(ctx *gin.Context) {
	var req model.RegisterReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, api_error.ErrorInvalidArguments(err))
		return
	}

	c, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	res, code, err := s.usersClient.Register(c, req)
	if err != nil {
		ctx.JSON(api_error.ErrorCode(code), api_error.ErrorResponse(err))
		return
	}
	ctx.JSON(http.StatusOK, gin.H{
		"accessToken":  res.AccessToken,
		"refreshToken": res.RefreshToken,
	})
}

func (s *Server) login(ctx *gin.Context) {
	var req model.LoginReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, api_error.ErrorInvalidArguments(err))
		return
	}

	c, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	res, code, err := s.usersClient.Login(c, req)
	if err != nil {
		ctx.JSON(api_error.ErrorCode(code), api_error.ErrorResponse(err))
		return
	}
	ctx.JSON(http.StatusOK, gin.H{
		"accessToken":  res.AccessToken,
		"refreshToken": res.RefreshToken,
	})
}

func (s *Server) refresh(ctx *gin.Context) {
	var req model.RefreshReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, api_error.ErrorInvalidArguments(err))
		return
	}

	c, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	res, code, err := s.usersClient.Refresh(c, req)
	if err != nil {
		ctx.JSON(api_error.ErrorCode(code), api_error.ErrorResponse(err))
		return
	}
	ctx.JSON(http.StatusOK, gin.H{
		"accessToken":  res.AccessToken,
		"refreshToken": res.RefreshToken,
	})
}

// getPublicProfile serves the header of someone else's profile.
//
// Outside the auth group, and deliberately so: a profile is public, which is why
// its posts and comments are readable while signed out too. The response type
// carries no email, role or blocked state, so there is nothing here that varies
// by who is asking.
func (s *Server) getPublicProfile(ctx *gin.Context) {
	c, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	res, code, err := s.usersClient.GetPublicProfile(c, ctx.Param("id"))
	if err != nil {
		ctx.JSON(api_error.ErrorCode(code), api_error.ErrorResponse(err))
		return
	}
	ctx.JSON(http.StatusOK, res.Profile)
}

func (s *Server) getUserById(ctx *gin.Context) {
	var req model.IDReq
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, api_error.ErrorInvalidArguments(err))
		return
	}

	c, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	res, code, err := s.usersClient.GetUserById(c, &req, model.AuthHeaders{})
	if err != nil {
		ctx.JSON(api_error.ErrorCode(code), api_error.ErrorResponse(err))
		return
	}
	ctx.JSON(http.StatusOK, newUserResponse(res.User))
}

func (s *Server) GetMe(ctx *gin.Context) {
	c, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	authPayload := ctx.MustGet(middleware.AuthorizationPayloadKey).(*string)
	headers := model.AuthHeaders{
		Token: *authPayload,
	}

	res, code, err := s.usersClient.GetMe(c, headers)
	if err != nil {
		ctx.JSON(api_error.ErrorCode(code), api_error.ErrorResponse(err))
		return
	}
	ctx.JSON(http.StatusOK, newUserResponse(res.User))

}

func (s *Server) listUsers(ctx *gin.Context) {
	c, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	authPayload := ctx.MustGet(middleware.AuthorizationPayloadKey).(*string)
	headers := model.AuthHeaders{
		Token: *authPayload,
	}

	res, code, err := s.usersClient.ListUsers(c, headers)
	if err != nil {
		ctx.JSON(api_error.ErrorCode(code), api_error.ErrorResponse(err))
		return
	}
	ctx.JSON(http.StatusOK, newUserResponses(res.Users))
}

func (s *Server) setUserBlocked(ctx *gin.Context) {
	var req model.SetUserBlockedReq
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, api_error.ErrorInvalidArguments(err))
		return
	}

	// The blocked state arrives as a path segment, e.g. /users/:id/block.
	blockSegment := strings.TrimPrefix(ctx.Param("action"), "/")
	req.IsBlocked = blockSegment == "block"

	c, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	authPayload := ctx.MustGet(middleware.AuthorizationPayloadKey).(*string)
	headers := model.AuthHeaders{
		Token: *authPayload,
	}

	res, code, err := s.usersClient.SetUserBlocked(c, req, headers)
	if err != nil {
		ctx.JSON(api_error.ErrorCode(code), api_error.ErrorResponse(err))
		return
	}

	// Drop the cached decision for this account so the change takes effect on
	// the target's very next request instead of after the cache TTL.
	s.middleware.InvalidateBlockedCache(res.Id)

	ctx.JSON(http.StatusOK, newUserResponse(res))
}

func (s *Server) updateUser(ctx *gin.Context) {
	var req model.UpdateUserReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, api_error.ErrorInvalidArguments(err))
		return
	}

	c, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	authPayload := ctx.MustGet(middleware.AuthorizationPayloadKey).(*string)
	headers := model.AuthHeaders{
		Token: *authPayload,
	}

	res, code, err := s.usersClient.UpdateUser(c, req, headers)
	if err != nil {
		ctx.JSON(api_error.ErrorCode(code), api_error.ErrorResponse(err))
		return
	}
	ctx.JSON(http.StatusOK, newUserResponse(res.User))
}

// maxAvatarUpload bounds the request body before it is read.
//
// A hard ceiling on the wire, separate from the 512KB the service enforces on
// stored bytes. The service cap is about what is reasonable to keep in a row;
// this one is about refusing to buffer an unbounded body from an untrusted
// caller. The extra 64KB of headroom covers transport overhead so a request
// carrying a legal avatar is never rejected here for a reason the service would
// have accepted.
const maxAvatarUpload = 512*1024 + 64*1024

// setUserAvatar replaces the caller's avatar.
//
// The body is the raw image, not multipart form data: this is a single binary
// upload with no accompanying fields, and multipart would add a parser and a
// boundary format to express nothing. The declared Content-Type is read only to
// be ignored -- the service sniffs the bytes, so a caller cannot talk it into
// storing a script under an image content type.
func (s *Server) setUserAvatar(ctx *gin.Context) {
	// Read with an explicit ceiling rather than ctx.Request.Body, so an
	// oversized upload is refused before it is buffered.
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxAvatarUpload)

	data, err := io.ReadAll(ctx.Request.Body)
	if err != nil {
		// MaxBytesReader surfaces its own error type here; report it as a bad
		// request rather than a fault, because the request is what is wrong.
		//
		// The message is emitted directly rather than through ErrorResponse on a
		// gRPC status. That status is meant for a service boundary this handler
		// does not have -- stringifying one produced "rpc error: code =
		// InvalidArgument desc = avatar is too large", handing the client a
		// transport envelope for a failure that never left the gateway.
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{
				"error": "avatar must be smaller than 512 KB",
			})
			return
		}
		ctx.JSON(http.StatusBadRequest, api_error.ErrorInvalidArguments(err))
		return
	}

	c, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	authPayload := ctx.MustGet(middleware.AuthorizationPayloadKey).(*string)
	res, code, err := s.usersClient.SetUserAvatar(c, data, model.AuthHeaders{Token: *authPayload})
	if err != nil {
		ctx.JSON(api_error.ErrorCode(code), api_error.ErrorResponse(err))
		return
	}
	ctx.JSON(http.StatusOK, newUserResponse(res.User))
}

func (s *Server) removeUserAvatar(ctx *gin.Context) {
	c, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	authPayload := ctx.MustGet(middleware.AuthorizationPayloadKey).(*string)
	res, code, err := s.usersClient.RemoveUserAvatar(c, model.AuthHeaders{Token: *authPayload})
	if err != nil {
		ctx.JSON(api_error.ErrorCode(code), api_error.ErrorResponse(err))
		return
	}
	ctx.JSON(http.StatusOK, newUserResponse(res.User))
}

// getUserAvatar serves a member's avatar bytes.
//
// Unauthenticated, because an avatar appears beside other members' posts and
// comments and requiring a token would mean an anonymous reader could not render
// anyone's picture.
//
// Cached hard and served with an ETag. The ETag is the avatar's updated-at
// timestamp rather than a hash of the bytes: the service exposes that timestamp
// precisely so a conditional request can be answered without reading the blob,
// and it changes on every upload. The Cache-Control window is long because an
// avatar is immutable once uploaded -- replacing it produces a new ETag, and
// every client holding the old one revalidates and gets the new image.
func (s *Server) getUserAvatar(ctx *gin.Context) {
	c, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	res, code, err := s.usersClient.GetUserAvatar(c, ctx.Param("id"))
	if err != nil {
		ctx.JSON(api_error.ErrorCode(code), api_error.ErrorResponse(err))
		return
	}

	// A member with no avatar is a 404 with an explicit empty-body signal rather
	// than a zero-length 200, so a client can tell "no picture" from "the request
	// produced nothing" without inspecting content type. The UI treats both the
	// same way -- render initials -- so this is about being unambiguous rather
	// than about the client doing something different.
	if len(res.Data) == 0 {
		ctx.Status(http.StatusNoContent)
		return
	}

	etag := fmt.Sprintf(`"%d"`, res.UpdatedAt)
	if match := ctx.GetHeader("If-None-Match"); match != "" {
		// Compare the strong tags only. A weak validator (W/"..") is deliberately
		// not honoured here: this is the one response where a stale byte-for-byte
		// match is acceptable, but honouring W/ would mean claiming the bytes are
		// unchanged when the server cannot cheaply prove it.
		if strings.TrimSpace(match) == etag {
			ctx.Status(http.StatusNotModified)
			return
		}
	}

	contentType := http.DetectContentType(res.Data)
	ctx.Header("Content-Type", contentType)
	ctx.Header("ETag", etag)
	ctx.Header("Cache-Control", "private, max-age=86400, must-revalidate")
	ctx.Header("Content-Length", strconv.Itoa(len(res.Data)))
	ctx.Data(http.StatusOK, contentType, res.Data)
}
