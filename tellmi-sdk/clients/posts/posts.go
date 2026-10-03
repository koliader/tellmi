package posts_client

import (
	"context"
	"strconv"

	"github.com/koliader/tellmi-sdk/errors/grpc"
	"github.com/koliader/tellmi-sdk/middleware"
	"github.com/koliader/tellmi-sdk/model"
	"github.com/koliader/tellmi-sdk/proto/pb"
	"google.golang.org/grpc/codes"
)

func (c *Client) CreatePost(ctx context.Context, req model.CreatePostReq, headers model.AuthHeaders) (*pb.Post, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := postsGrpcServiceClient.CreatePost(authCtx, &pb.CreatePostReq{
		Title:       req.Title,
		Description: req.Description,
		CategoryId:  req.CategoryID,
	})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) ListPosts(ctx context.Context, req model.ListPostsReq) (*pb.ListPostsRes, *codes.Code, error) {
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := postsGrpcServiceClient.ListPosts(ctx, &pb.ListPostsReq{
		Limit:      int32(req.Limit),
		Offset:     int32(req.Offset),
		Search:     req.Search,
		CategoryId: req.CategoryID,
		Sort:       req.Sort,
		UserId:     req.UserID,
	})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) GetPostByID(ctx context.Context, req *model.IDReq) (*pb.PostRow, *codes.Code, error) {
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	id, err := strconv.ParseInt(req.ID, 10, 64)
	if err != nil {
		return nil, nil, errgrpc.ErrorResponse(err)
	}

	res, err := postsGrpcServiceClient.GetPostByID(ctx, &pb.GetByIDReq{Id: id})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) EditPost(ctx context.Context, req model.EditPostReq, headers model.AuthHeaders) (*pb.Post, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := postsGrpcServiceClient.EditPost(authCtx, &pb.EditPostReq{
		Id:          req.ID,
		Title:       req.Title,
		Description: req.Description,
		CategoryId:  req.CategoryID,
	})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) RestorePost(ctx context.Context, req *model.IDReq, headers model.AuthHeaders) (*pb.Success, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	id, err := strconv.ParseInt(req.ID, 10, 64)
	if err != nil {
		return nil, nil, errgrpc.ErrorResponse(err)
	}

	res, err := postsGrpcServiceClient.RestorePost(authCtx, &pb.GetByIDReq{Id: id})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) DeletePost(ctx context.Context, req *model.IDReq, headers model.AuthHeaders) (*pb.Success, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	id, err := strconv.ParseInt(req.ID, 10, 64)
	if err != nil {
		return nil, nil, err
	}

	res, err := postsGrpcServiceClient.DeletePost(authCtx, &pb.GetByIDReq{Id: id})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

// Categories

func (c *Client) CreateCategory(ctx context.Context, req model.CreateCategoryReq, headers model.AuthHeaders) (*pb.Category, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := postsGrpcServiceClient.CreateCategory(authCtx, &pb.CreateCategoryReq{Name: req.Name, Color: req.Color})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) ListCategories(ctx context.Context) (*pb.ListCategoriesRes, *codes.Code, error) {
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := postsGrpcServiceClient.ListCategories(ctx, &pb.Empty{})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) EditCategory(ctx context.Context, req model.EditCategoryReq, headers model.AuthHeaders) (*pb.Success, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := postsGrpcServiceClient.EditCategory(authCtx, &pb.EditCategoryReq{
		Id:    req.ID,
		Name:  req.Name,
		Color: req.Color,
	})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) DeleteCategory(ctx context.Context, req *model.IDReq, headers model.AuthHeaders) (*pb.Success, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	id, err := strconv.ParseInt(req.ID, 10, 64)
	if err != nil {
		return nil, nil, errgrpc.ErrorResponse(err)
	}

	res, err := postsGrpcServiceClient.DeleteCategory(authCtx, &pb.GetByIDReq{Id: id})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

// Comments

func (c *Client) CreateComment(ctx context.Context, req model.CreateCommentReq, headers model.AuthHeaders) (*pb.Comment, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := postsGrpcServiceClient.CreateComment(authCtx, &pb.CreateCommentReq{
		Comment: req.Comment,
		PostId:  req.PostID,
	})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

// ListCommentsByUser takes no auth headers: a profile is public, so this is
// readable while signed out, the same as GetPostByID.
func (c *Client) ListCommentsByUser(ctx context.Context, req model.ListCommentsByUserReq) (*pb.ListCommentsByUserRes, *codes.Code, error) {
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := postsGrpcServiceClient.ListCommentsByUser(ctx, &pb.ListCommentsByUserReq{
		UserId: req.UserID,
		Limit:  int32(req.Limit),
		Offset: int32(req.Offset),
	})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) ListCommentsByPost(ctx context.Context, req *model.IDReq) (*pb.ListCommentsRes, *codes.Code, error) {
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	id, err := strconv.ParseInt(req.ID, 10, 64)
	if err != nil {
		return nil, nil, err
	}

	res, err := postsGrpcServiceClient.ListCommentsByPost(ctx, &pb.GetByIDReq{Id: id})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) EditComment(ctx context.Context, req model.EditCommentReq, headers model.AuthHeaders) (*pb.Comment, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := postsGrpcServiceClient.EditComment(authCtx, &pb.EditCommentReq{
		Id:      req.ID,
		Comment: req.Comment,
	})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) DeleteComment(ctx context.Context, req *model.IDReq, headers model.AuthHeaders) (*pb.Success, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	id, err := strconv.ParseInt(req.ID, 10, 64)
	if err != nil {
		return nil, nil, err
	}

	res, err := postsGrpcServiceClient.DeleteComment(authCtx, &pb.GetByIDReq{Id: id})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}
