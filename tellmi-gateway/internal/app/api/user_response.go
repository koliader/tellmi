package api

import (
	pb "github.com/koliader/tellmi-sdk/proto/pb"
)

/*
 * userResponse is the JSON shape the API returns for a member, and it is declared
 * here rather than letting gin's encoder marshal pb.User directly.
 *
 * Two reasons, both of which bit during development of the profile page:
 *
 * 1. protoc-gen-go tags every scalar `omitempty`, so a false `hasAvatar` and a
 *    zero `avatarUpdatedAt` are dropped from the body entirely. The field added
 *    specifically so a client could stop inferring "no avatar" from a missing
 *    value was itself missing whenever the answer was false. With an explicit
 *    struct the zero values are always present, and "absent" once again means
 *    only "old server".
 *
 * 2. Handing back the protobuf struct leaked the transport's envelope. `res.User`
 *    is a UserRes, so the raw marshal produced `{"user":{...}}` from every
 *    handler that returned it, while a handler returning `res` produced the bare
 *    object -- the same resource under two shapes depending on the route.
 *
 * `omitempty` is kept on the genuinely optional fields, because "" and 0 are not
 * useful things to hand a client and no client needs to tell them apart from
 * absent. The two booleans are the exception and are always emitted.
 */
type userResponse struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	// Always emitted, including when false. A missing `isBlocked` is a client
	// guess; a missing `hasAvatar` is worse, because every account without a
	// picture would be indistinguishable from an old server that never had the
	// concept.
	IsBlocked bool `json:"isBlocked"`
	// Empty for accounts registered before an address was collected.
	Email string `json:"email"`
	// Join date as Unix epoch milliseconds.
	CreatedAt int64 `json:"createdAt"`
	// Free text, empty when unset.
	Bio string `json:"bio"`
	// Whether an avatar is set, and when it last changed (Unix ms, 0 when none).
	// Both always present so a client can build the avatar URL and decide between
	// the image and an initials fallback without special-casing absence.
	HasAvatar       bool  `json:"hasAvatar"`
	AvatarUpdatedAt int64 `json:"avatarUpdatedAt"`
}

func newUserResponse(user *pb.User) userResponse {
	if user == nil {
		return userResponse{}
	}
	return userResponse{
		ID:              user.GetId(),
		Username:        user.GetUsername(),
		Role:            user.GetRole(),
		IsBlocked:       user.GetIsBlocked(),
		Email:           user.GetEmail(),
		CreatedAt:       user.GetCreatedAt(),
		Bio:             user.GetBio(),
		HasAvatar:       user.GetHasAvatar(),
		AvatarUpdatedAt: user.GetAvatarUpdatedAt(),
	}
}

func newUserResponses(users []*pb.User) []userResponse {
	converted := make([]userResponse, 0, len(users))
	for _, user := range users {
		converted = append(converted, newUserResponse(user))
	}
	return converted
}
