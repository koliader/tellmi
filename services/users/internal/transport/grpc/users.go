package users_server

import (
	"context"

	apperr "github.com/koliader/tellmi-sdk/errors"
	"github.com/koliader/tellmi-sdk/proto/pb"
	users_service "github.com/koliader/tellmi-users/internal/service/users"
	"github.com/koliader/tellmi-users/internal/transport/grpc/converter"
)

func (s *Server) Register(ctx context.Context, req *pb.RegisterReq) (*pb.AuthRes, error) {
	tokens, err := s.users_service.Register(ctx, users_service.RegisterParams{
		Username: req.GetUsername(),
		Password: req.GetPassword(),
		Email:    req.GetEmail(),
	})
	if err != nil {
		return nil, err
	}
	return converter.ConvertTokens(tokens), nil
}

func (s *Server) Login(ctx context.Context, req *pb.LoginReq) (*pb.AuthRes, error) {
	tokens, err := s.users_service.Login(ctx, req.GetUsername(), req.GetPassword())
	if err != nil {
		return nil, err
	}
	return converter.ConvertTokens(tokens), nil
}

func (s *Server) Refresh(ctx context.Context, req *pb.RefreshReq) (*pb.RefreshRes, error) {
	tokens, err := s.users_service.Refresh(ctx, req.GetRefreshToken())
	if err != nil {
		return nil, err
	}
	return &pb.RefreshRes{AccessToken: tokens.AccessToken, RefreshToken: tokens.RefreshToken}, nil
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
	profile, err := s.users_service.GetPublicProfile(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &pb.PublicProfileRes{Profile: converter.ConvertPublicProfile(profile)}, nil
}

func (s *Server) GetUserById(ctx context.Context, req *pb.IdReq) (*pb.UserRes, error) {
	_, err := s.middleware.AuthorizeAdmin(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize admin: %v", err)
	}

	user, err := s.users_service.GetUserById(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &pb.UserRes{User: converter.ConvertUser(*user)}, nil
}

func (s *Server) GetMe(ctx context.Context, req *pb.Empty) (*pb.UserRes, error) {
	payload, err := s.middleware.AuthorizeUser(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize admin: %v", err)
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
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize user: %v", err)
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
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize user: %v", err)
	}

	user, err := s.users_service.SetUserBlocked(ctx, req.GetId(), req.GetIsBlocked(), payload)
	if err != nil {
		return nil, err
	}
	return &pb.UserRes{User: converter.ConvertUser(*user)}, nil
}

func (s *Server) UpdateUser(ctx context.Context, req *pb.UpdateUserReq) (*pb.UserRes, error) {
	payload, err := s.middleware.AuthorizeUser(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize user: %v", err)
	}

	user, err := s.users_service.UpdateUser(ctx, users_service.UpdateProfileParams{
		Username: req.GetUsername(),
		Email:    req.GetEmail(),
		Bio:      req.GetBio(),
	}, payload)
	if err != nil {
		return nil, err
	}
	return &pb.UserRes{User: converter.ConvertUser(*user)}, nil
}

func (s *Server) SetUserAvatar(ctx context.Context, req *pb.SetUserAvatarReq) (*pb.UserRes, error) {
	payload, err := s.middleware.AuthorizeUser(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize user: %v", err)
	}

	user, err := s.users_service.SetUserAvatar(ctx, req.GetData(), payload)
	if err != nil {
		return nil, err
	}
	return &pb.UserRes{User: converter.ConvertUser(*user)}, nil
}

func (s *Server) RemoveUserAvatar(ctx context.Context, _ *pb.Empty) (*pb.UserRes, error) {
	payload, err := s.middleware.AuthorizeUser(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize user: %v", err)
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
	return converter.ConvertAvatar(avatar), nil
}
