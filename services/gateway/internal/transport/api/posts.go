package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/koliader/tellmi-sdk/model"
)

func (s *Server) createPost(ctx *gin.Context) {
	var req model.CreatePostReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		badRequest(ctx, err)
		return
	}

	headers := authHeaders(ctx)

	res, code, err := s.postsClient.CreatePost(ctx, req, headers)
	if err != nil {
		fail(ctx, code, err)
		return
	}
	ctx.JSON(http.StatusOK, res)
}

func (s *Server) listPosts(ctx *gin.Context) {
	var req model.ListPostsReq
	if err := ctx.ShouldBindQuery(&req); err != nil {
		badRequest(ctx, err)
		return
	}

	res, code, err := s.postsClient.ListPosts(ctx, req)
	if err != nil {
		fail(ctx, code, err)
		return
	}
	ctx.JSON(http.StatusOK, newPostsListResponse(res))
}

func (s *Server) getPostByID(ctx *gin.Context) {
	var req model.IDReq
	if err := ctx.ShouldBindUri(&req); err != nil {
		badRequest(ctx, err)
		return
	}

	res, code, err := s.postsClient.GetPostByID(ctx, &req)
	if err != nil {
		fail(ctx, code, err)
		return
	}
	ctx.JSON(http.StatusOK, res)
}

func (s *Server) editPost(ctx *gin.Context) {
	var req model.EditPostReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		badRequest(ctx, err)
		return
	}

	headers := authHeaders(ctx)

	res, code, err := s.postsClient.EditPost(ctx, req, headers)
	if err != nil {
		fail(ctx, code, err)
		return
	}
	ctx.JSON(http.StatusOK, res)
}

func (s *Server) deletePost(ctx *gin.Context) {
	var req model.IDReq
	if err := ctx.ShouldBindUri(&req); err != nil {
		badRequest(ctx, err)
		return
	}

	headers := authHeaders(ctx)

	res, code, err := s.postsClient.DeletePost(ctx, &req, headers)
	if err != nil {
		fail(ctx, code, err)
		return
	}
	ctx.JSON(http.StatusOK, res)
}

/*
 * restorePost is the other end of the delete.
 *
 * Exposed because an undo is only honest if the server can actually put the post
 * back: recreating it client-side would mint a new id, drop the comments and break
 * any link already shared to it.
 */
func (s *Server) restorePost(ctx *gin.Context) {
	var req model.IDReq
	if err := ctx.ShouldBindUri(&req); err != nil {
		badRequest(ctx, err)
		return
	}

	headers := authHeaders(ctx)

	res, code, err := s.postsClient.RestorePost(ctx, &req, headers)
	if err != nil {
		fail(ctx, code, err)
		return
	}
	ctx.JSON(http.StatusOK, res)
}
