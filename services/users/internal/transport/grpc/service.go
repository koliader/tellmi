package users_server

import (
	"context"

	"github.com/koliader/tellmi-sdk/token"
	users_service "github.com/koliader/tellmi-users/internal/service/users"
	db "github.com/koliader/tellmi-users/internal/store/db/sqlc"
)

// UserService is the business logic the gRPC handlers call into. It knows
// nothing of protobuf: requests and responses are converted here.
type UserService interface {
	Register(ctx context.Context, req users_service.RegisterParams) (*users_service.Tokens, error)
	Login(ctx context.Context, username, password string) (*users_service.Tokens, error)
	Refresh(ctx context.Context, refreshToken string) (*users_service.Tokens, error)
	GetUserById(ctx context.Context, id string) (*db.User, error)
	GetPublicProfile(ctx context.Context, id string) (*users_service.PublicProfile, error)
	GetMe(ctx context.Context, payload *token.Payload) (*db.User, error)
	ListUsers(ctx context.Context) (*[]db.User, error)
	UpdateUser(ctx context.Context, req users_service.UpdateProfileParams, payload *token.Payload) (*db.User, error)
	SetUserAvatar(ctx context.Context, data []byte, payload *token.Payload) (*db.User, error)
	RemoveUserAvatar(ctx context.Context, payload *token.Payload) (*db.User, error)
	GetUserAvatar(ctx context.Context, id string) (*users_service.Avatar, error)
	SetUserBlocked(ctx context.Context, id string, isBlocked bool, payload *token.Payload) (*db.User, error)
}
