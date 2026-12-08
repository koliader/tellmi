package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/koliader/tellmi-sdk/model"
	"github.com/koliader/tellmi-sdk/proto/pb"
)

func (s *Server) createCategory(ctx *gin.Context) {
	var req model.CreateCategoryReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		badRequest(ctx, err)
		return
	}

	headers := authHeaders(ctx)

	res, code, err := s.postsClient.CreateCategory(ctx, req, headers)
	if err != nil {
		fail(ctx, code, err)
		return
	}

	ctx.JSON(http.StatusOK, res)
}

func (s *Server) listCategories(ctx *gin.Context) {
	res, code, err := s.postsClient.ListCategories(ctx)
	if err != nil {
		fail(ctx, code, err)
		return
	}
	categories := res.Categories
	if categories == nil {
		categories = []*pb.Category{}
	}
	ctx.JSON(http.StatusOK, categories)
}

func (s *Server) editCategory(ctx *gin.Context) {
	var req model.EditCategoryReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		badRequest(ctx, err)
		return
	}

	headers := authHeaders(ctx)

	res, code, err := s.postsClient.EditCategory(ctx, req, headers)
	if err != nil {
		fail(ctx, code, err)
		return
	}
	ctx.JSON(http.StatusOK, res)
}

func (s *Server) deleteCategory(ctx *gin.Context) {
	var req model.IDReq
	if err := ctx.ShouldBindUri(&req); err != nil {
		badRequest(ctx, err)
		return
	}

	headers := authHeaders(ctx)

	res, code, err := s.postsClient.DeleteCategory(ctx, &req, headers)
	if err != nil {
		fail(ctx, code, err)
		return
	}
	ctx.JSON(http.StatusOK, res)
}
