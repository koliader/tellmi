package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/koliader/tellmi-sdk/model"
	"github.com/koliader/tellmi-sdk/proto/pb"
)

func (s *Server) createComment(ctx *gin.Context) {
	var req model.CreateCommentReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		badRequest(ctx, err)
		return
	}

	headers := authHeaders(ctx)

	res, code, err := s.postsClient.CreateComment(ctx, req, headers)
	if err != nil {
		fail(ctx, code, err)
		return
	}
	ctx.JSON(http.StatusOK, res)
}

// listCommentsByUser serves the comments tab on a profile.
//
// Registered outside the auth group, like listPosts and getPostByID: a profile is
// public, so a reader who is not signed in can still see what its author has
// written. A comment list is no more sensitive than the post it sits on.
func (s *Server) listCommentsByUser(ctx *gin.Context) {
	var req model.ListCommentsByUserReq
	// Two binders, because the request splits across two places: the member is a
	// path segment and the page window is the query string. Binding only the
	// query left UserID empty, which reached the service as an unparseable uuid
	// and answered every request with "invalid user id".
	if err := ctx.ShouldBindUri(&req); err != nil {
		badRequest(ctx, err)
		return
	}
	if err := ctx.ShouldBindQuery(&req); err != nil {
		badRequest(ctx, err)
		return
	}

	res, code, err := s.postsClient.ListCommentsByUser(ctx, req)
	if err != nil {
		fail(ctx, code, err)
		return
	}
	ctx.JSON(http.StatusOK, newCommentsListResponse(res))
}

func (s *Server) listCommentsByPost(ctx *gin.Context) {
	var req model.IDReq
	if err := ctx.ShouldBindUri(&req); err != nil {
		badRequest(ctx, err)
		return
	}

	res, code, err := s.postsClient.ListCommentsByPost(ctx, &req)
	if err != nil {
		fail(ctx, code, err)
		return
	}
	// A nil slice would serialise as `null`, which clients have to guard
	// against; an empty list is the expected shape for a post with no replies.
	if res.Comments == nil {
		ctx.JSON(http.StatusOK, []*pb.CommentRow{})
		return
	}
	ctx.JSON(http.StatusOK, res.Comments)
}

func (s *Server) editComment(ctx *gin.Context) {
	var req model.EditCommentReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		badRequest(ctx, err)
		return
	}

	headers := authHeaders(ctx)

	res, code, err := s.postsClient.EditComment(ctx, req, headers)
	if err != nil {
		fail(ctx, code, err)
		return
	}
	ctx.JSON(http.StatusOK, res)
}

func (s *Server) deleteComment(ctx *gin.Context) {
	var req model.IDReq
	if err := ctx.ShouldBindUri(&req); err != nil {
		badRequest(ctx, err)
		return
	}

	headers := authHeaders(ctx)

	res, code, err := s.postsClient.DeleteComment(ctx, &req, headers)
	if err != nil {
		fail(ctx, code, err)
		return
	}
	ctx.JSON(http.StatusOK, res)
}
