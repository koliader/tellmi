package users_server

import (
	"context"

	"github.com/koliader/tellmi-sdk/errors/service"
	"github.com/koliader/tellmi-sdk/proto/pb"
	"github.com/koliader/tellmi-users/internal/transport/grpc/converter"
	"google.golang.org/grpc/codes"
)

func (s *Server) Register(ctx context.Context, req *pb.RegisterReq) (*pb.AuthRes, error) {
	return s.users_service.Register(ctx, req)
}

func (s *Server) Login(ctx context.Context, req *pb.LoginReq) (*pb.AuthRes, error) {
	return s.users_service.Login(ctx, req)
}

func (s *Server) Refresh(ctx context.Context, req *pb.RefreshReq) (*pb.RefreshRes, error) {
	return s.users_service.Refresh(ctx, req)
}

// GetPublicProfile takes no token. A profile is public: the posts it lists are
// readable while signed out, so gating the header and bio behind a login would
// make a public page depend on a session.
//
// Authorisation is deliberately absent rather than merely relaxed -- there is no
// caller identity to check, because nothing about the answer varies by who is
// asking. The response type carries no address, no role and no blocked state, so
// there is nothing here that could be anyone's but the member's own.
func (s *Server) GetPublicProfile(ctx context.Context, req *pb.IdReq) (*pb.PublicProfileRes, error) {
	profile, err := s.users_service.GetPublicProfile(ctx, req)
	if err != nil {
		return nil, err
	}
	return &pb.PublicProfileRes{Profile: profile}, nil
}

func (s *Server) GetUserById(ctx context.Context, req *pb.IdReq) (*pb.UserRes, error) {
	_, err := s.middleware.AuthorizeAdmin(ctx)
	if err != nil {
		return nil, errsvc.ErrorResponse(codes.Unauthenticated, "error to authorize admin: %v", err)
	}

	user, err := s.users_service.GetUserById(ctx, req)
	if err != nil {
		return nil, err
	}
	return &pb.UserRes{User: converter.ConvertUser(*user)}, nil
}

func (s *Server) GetMe(ctx context.Context, req *pb.Empty) (*pb.UserRes, error) {
	payload, err := s.middleware.AuthorizeUser(ctx)
	if err != nil {
		return nil, errsvc.ErrorResponse(codes.Unauthenticated, "error to authorize admin: %v", err)
	}

	user, err := s.users_service.GetMe(ctx, payload)
	if err != nil {
		return nil, err
	}
	return &pb.UserRes{User: converter.ConvertUser(*user)}, nil
}

func (s *Server) ListUsers(ctx context.Context, req *pb.Empty) (*pb.ListUserRes, error) {
	_, err := s.middleware.AuthorizeAdmin(ctx)
	if err != nil {
		return nil, errsvc.ErrorResponse(codes.Unauthenticated, "error to authorize user: %v", err)
	}

	users, err := s.users_service.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	return &pb.ListUserRes{Users: converter.ConvertUsers(*users)}, nil
}

func (s *Server) SetUserBlocked(ctx context.Context, req *pb.SetUserBlockedReq) (*pb.UserRes, error) {
	payload, err := s.middleware.AuthorizeAdmin(ctx)
	if err != nil {
		return nil, errsvc.ErrorResponse(codes.Unauthenticated, "error to authorize user: %v", err)
	}

	user, err := s.users_service.SetUserBlocked(ctx, req, payload)
	if err != nil {
		return nil, err
	}
	return &pb.UserRes{User: converter.ConvertUser(*user)}, nil
}

func (s *Server) UpdateUser(ctx context.Context, req *pb.UpdateUserReq) (*pb.UserRes, error) {
	payload, err := s.middleware.AuthorizeUser(ctx)
	if err != nil {
		return nil, errsvc.ErrorResponse(codes.Unauthenticated, "error to authorize user: %v", err)
	}

	user, err := s.users_service.UpdateUser(ctx, req, payload)
	if err != nil {
		return nil, err
	}
	return &pb.UserRes{User: converter.ConvertUser(*user)}, nil
}

func (s *Server) SetUserAvatar(ctx context.Context, req *pb.SetUserAvatarReq) (*pb.UserRes, error) {
	payload, err := s.middleware.AuthorizeUser(ctx)
	if err != nil {
		return nil, errsvc.ErrorResponse(codes.Unauthenticated, "error to authorize user: %v", err)
	}

	user, err := s.users_service.SetUserAvatar(ctx, req, payload)
	if err != nil {
		return nil, err
	}
	return &pb.UserRes{User: converter.ConvertUser(*user)}, nil
}

func (s *Server) RemoveUserAvatar(ctx context.Context, _ *pb.Empty) (*pb.UserRes, error) {
	payload, err := s.middleware.AuthorizeUser(ctx)
	if err != nil {
		return nil, errsvc.ErrorResponse(codes.Unauthenticated, "error to authorize user: %v", err)
	}

	user, err := s.users_service.RemoveUserAvatar(ctx, payload)
	if err != nil {
		return nil, err
	}
	return &pb.UserRes{User: converter.ConvertUser(*user)}, nil
}

// GetUserAvatar takes no token on purpose. An avatar is public content that sits
// beside other members' posts, so requiring authorisation here would make the
// ordinary case -- rendering someone's picture on a page you are reading --
// fail for anyone not signed in.
func (s *Server) GetUserAvatar(ctx context.Context, req *pb.IdReq) (*pb.AvatarRes, error) {
	avatar, err := s.users_service.GetUserAvatar(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return avatar, nil
}
