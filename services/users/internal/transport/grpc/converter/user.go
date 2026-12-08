package converter

import (
	"github.com/koliader/tellmi-sdk/proto/pb"
	users_service "github.com/koliader/tellmi-users/internal/service/users"
	db "github.com/koliader/tellmi-users/internal/store/db/sqlc"
)

func ConvertUser(user db.User) *pb.User {
	converted := &pb.User{
		Id:        user.ID.String(),
		Username:  user.Username,
		Role:      user.Role,
		IsBlocked: user.IsBlocked,
		CreatedAt: user.CreatedAt.UnixMilli(),
	}

	// email, bio and avatar are all nullable columns, so each is only set when
	// the row actually carries a value. proto3 would render an unset string as ""
	// regardless, but the pointers still have to be nil-checked to be read at all.
	if user.Email != nil {
		converted.Email = *user.Email
	}
	if user.Bio != nil {
		converted.Bio = *user.Bio
	}

	// Presence is reported explicitly rather than inferred from the timestamp,
	// because the bytes themselves never travel here -- only a client that
	// fetches /avatars/:id needs to know there is something to fetch.
	converted.HasAvatar = user.Avatar != nil
	if user.AvatarUpdatedAt.Valid {
		converted.AvatarUpdatedAt = user.AvatarUpdatedAt.Time.UnixMilli()
	}

	return converted
}

func ConvertUsers(users []db.User) []*pb.User {
	converted := make([]*pb.User, 0, len(users))
	for _, user := range users {
		converted = append(converted, ConvertUser(user))
	}
	return converted
}

func ConvertTokens(tokens *users_service.Tokens) *pb.AuthRes {
	return &pb.AuthRes{AccessToken: tokens.AccessToken, RefreshToken: tokens.RefreshToken}
}

func ConvertPublicProfile(profile *users_service.PublicProfile) *pb.PublicProfile {
	converted := &pb.PublicProfile{
		Id:        profile.ID.String(),
		Username:  profile.Username,
		Bio:       profile.Bio,
		CreatedAt: profile.CreatedAt.UnixMilli(),
		HasAvatar: profile.HasAvatar,
	}
	if profile.AvatarUpdatedAt != nil {
		converted.AvatarUpdatedAt = profile.AvatarUpdatedAt.UnixMilli()
	}
	return converted
}

func ConvertAvatar(avatar *users_service.Avatar) *pb.AvatarRes {
	converted := &pb.AvatarRes{Data: avatar.Data}
	if avatar.UpdatedAt != nil {
		converted.UpdatedAt = avatar.UpdatedAt.UnixMilli()
	}
	return converted
}
