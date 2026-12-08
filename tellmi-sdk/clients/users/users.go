package users_client

import (
	"context"

	"github.com/koliader/tellmi-sdk/errors/grpc"
	"github.com/koliader/tellmi-sdk/middleware"
	"github.com/koliader/tellmi-sdk/model"
	"github.com/koliader/tellmi-sdk/proto/pb"
	"google.golang.org/grpc/codes"
)

func (c *Client) Register(ctx context.Context, req model.RegisterReq) (*pb.AuthRes, *codes.Code, error) {
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := usersGrpcServiceClient.Register(ctx, &pb.RegisterReq{
		Username: req.Username,
		Password: req.Password,
		Email:    req.Email,
	})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

// SetUserBlocked blocks or unblocks an account. Administrators only.
func (c *Client) SetUserBlocked(
	ctx context.Context,
	req model.SetUserBlockedReq,
	headers model.AuthHeaders,
) (*pb.User, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&authCtx); err != nil {
		return nil, nil, err
	}

	res, err := usersGrpcServiceClient.SetUserBlocked(authCtx, &pb.SetUserBlockedReq{
		Id:        req.ID,
		IsBlocked: req.IsBlocked,
	})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res.User, nil, nil
}

func (c *Client) Login(ctx context.Context, req model.LoginReq) (*pb.AuthRes, *codes.Code, error) {
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := usersGrpcServiceClient.Login(ctx, &pb.LoginReq{
		Username: req.Username,
		Password: req.Password,
	})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) Refresh(ctx context.Context, req model.RefreshReq) (*pb.RefreshRes, *codes.Code, error) {
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := usersGrpcServiceClient.Refresh(ctx, &pb.RefreshReq{
		RefreshToken: req.RefreshToken,
	})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

// GetPublicProfile takes no auth headers, matching the rpc: a profile is public.
func (c *Client) GetPublicProfile(ctx context.Context, id string) (*pb.PublicProfileRes, *codes.Code, error) {
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := usersGrpcServiceClient.GetPublicProfile(ctx, &pb.IdReq{Id: id})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) GetUserById(ctx context.Context, req *model.IDReq, headers model.AuthHeaders) (*pb.UserRes, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := usersGrpcServiceClient.GetUserById(authCtx, &pb.IdReq{Id: req.ID})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) GetMe(ctx context.Context, headers model.AuthHeaders) (*pb.UserRes, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := usersGrpcServiceClient.GetMe(authCtx, &pb.Empty{})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) ListUsers(ctx context.Context, headers model.AuthHeaders) (*pb.ListUserRes, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := usersGrpcServiceClient.ListUsers(authCtx, &pb.Empty{})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) UpdateUser(ctx context.Context, req model.UpdateUserReq, headers model.AuthHeaders) (*pb.UserRes, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := usersGrpcServiceClient.UpdateUser(authCtx, &pb.UpdateUserReq{
		Username: req.Username,
		Email:    req.Email,
		Bio:      req.Bio,
	})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

// SetUserAvatar replaces the stored avatar. The service validates the bytes as an
// image and applies its own size cap, so nothing is trusted from the client here
// beyond "this is meant to be an avatar".
func (c *Client) SetUserAvatar(ctx context.Context, data []byte, headers model.AuthHeaders) (*pb.UserRes, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := usersGrpcServiceClient.SetUserAvatar(authCtx, &pb.SetUserAvatarReq{
		Data: data,
	})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

func (c *Client) RemoveUserAvatar(ctx context.Context, headers model.AuthHeaders) (*pb.UserRes, *codes.Code, error) {
	authCtx := middleware.CreateAuthMetadata(ctx, headers.Token)
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := usersGrpcServiceClient.RemoveUserAvatar(authCtx, &pb.Empty{})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}

// GetUserAvatar is unauthenticated, matching the rpc: an avatar is public
// content that appears beside other members' posts.
func (c *Client) GetUserAvatar(ctx context.Context, id string) (*pb.AvatarRes, *codes.Code, error) {
	if err := c.Connect(&ctx); err != nil {
		return nil, nil, err
	}

	res, err := usersGrpcServiceClient.GetUserAvatar(ctx, &pb.IdReq{Id: id})
	if err != nil {
		return nil, errgrpc.GetErrorCode(err), errgrpc.ErrorResponse(err)
	}

	return res, nil, nil
}
