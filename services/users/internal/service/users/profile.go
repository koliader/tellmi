package users_service

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	apperr "github.com/koliader/tellmi-sdk/errors"
	errdb "github.com/koliader/tellmi-sdk/errors/db"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
	"github.com/koliader/tellmi-sdk/token"
	db_store "github.com/koliader/tellmi-users/internal/store/db/sqlc"
)

// normaliseOptional turns a blank profile field into SQL NULL.
//
// Without this, clearing the email field would store an empty string, which is
// not the same as having no email: users_email_key is a partial unique index
// over every non-NULL value, so the first member to clear their email to ""
// would collide with the next on a value neither of them can see or correct.
func normaliseOptional(s string) *string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// detectImageContentType sniffs the leading bytes and reports the type.
//
// The client's declared Content-Type is deliberately not consulted, because it
// is attacker-controlled: trusting it would let a caller store an arbitrary
// payload labelled as an image and have the browser execute it when the avatar
// URL loads. http.DetectContentType reads the bytes themselves.
//
// SVG is excluded on purpose. It is a scriptable document, so serving one from
// the app's own origin turns that origin into a script execution target.
func detectImageContentType(data []byte) (string, bool) {
	switch contentType := http.DetectContentType(data); contentType {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return contentType, true
	default:
		return "", false
	}
}

// GetPublicProfile returns only the fields anyone may see about a member.
//
// A distinct type rather than a filtered copy of User, so that "email" is not
// present in the return value at all. Reusing db_store.User here and dropping
// fields at the edge would keep an address one careless change away from being
// served to anyone who asks.
func (s *Service) GetPublicProfile(ctx context.Context, req *pb.IdReq) (*pb.PublicProfile, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, apperr.New(apperr.InvalidArgument, "invalid UUID")
	}

	user, err := s.store.GetUserById(ctx, id)
	if err != nil {
		if err == pgx.ErrNoRows {
			// NotFound rather than the AuthError GetUserById returns: a login
			// failure should not read as "not signed in", and a profile page for
			// a member who does not exist is a plain 404.
			return nil, apperr.New(apperr.NotFound, userNotFound)
		}
		return nil, apperr.New(apperr.Internal, "error to get user: %v", err)
	}

	profile := &pb.PublicProfile{
		Id:        user.ID.String(),
		Username:  user.Username,
		CreatedAt: user.CreatedAt.UnixMilli(),
		HasAvatar: user.Avatar != nil,
	}
	if user.Bio != nil {
		profile.Bio = *user.Bio
	}
	if user.AvatarUpdatedAt.Valid {
		profile.AvatarUpdatedAt = user.AvatarUpdatedAt.Time.UnixMilli()
	}
	return profile, nil
}

func (s *Service) GetMe(ctx context.Context, payload *token.Payload) (*db_store.User, error) {
	user, err := s.store.GetUserById(ctx, payload.ID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperr.AuthError(fmt.Errorf("%v", userNotFound))
		}
		return nil, apperr.New(apperr.Internal, "error to get user")
	}
	return &user, nil
}

// UpdateUser replaces the member's editable profile.
//
// The request is the complete desired state rather than a patch, so an empty
// field means "clear this" and not "leave it alone". The alternative -- treating
// an omitted field as unchanged -- cannot express removing an email at all,
// because the one value that means "no email" is also the one value that means
// "the client did not send it".
//
// Returns AlreadyExists with a field-specific message when the username or the
// email is already in use. The two are separated because the member's next
// action differs: one is a rename, the other is a different address.
func (s *Service) UpdateUser(ctx context.Context, req *pb.UpdateUserReq, payload *token.Payload) (*db_store.User, error) {
	username := strings.TrimSpace(req.GetUsername())
	if len(username) < 3 || len(username) > 32 {
		return nil, apperr.New(apperr.InvalidArgument,
			"username must be between 3 and 32 characters")
	}

	bio := strings.TrimSpace(req.GetBio())
	if len([]rune(bio)) > maxBioLength {
		// Counted in runes, not bytes: a bio of 200 emoji is 800 bytes but reads
		// as 200 characters, and rejecting it against a character limit the
		// author can see would be baffling.
		return nil, apperr.New(apperr.InvalidArgument,
			"bio must be at most %d characters", maxBioLength)
	}

	// Read first so the replica only hears about a change it needs to make. An
	// email or bio edit must not invalidate the posts cache, which is keyed on
	// denormalised user rows: publishing an event for a rename that did not
	// happen would drop the whole feed cache for no reason.
	current, err := s.store.GetUserById(ctx, payload.ID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperr.New(apperr.NotFound, userNotFound)
		}
		return nil, apperr.New(apperr.Internal, "error to get user: %v", err)
	}

	arg := db_store.UpdateUserProfileParams{
		ID:       payload.ID,
		Username: username,
		Email:    normaliseOptional(req.GetEmail()),
		Bio:      normaliseOptional(bio),
	}

	var updatedUser db_store.User
	err = s.store.ExecTx(ctx, func(q *db_store.Queries) error {
		updated, err := q.UpdateUserProfile(ctx, arg)
		if err != nil {
			return err
		}
		updatedUser = updated

		if username == current.Username {
			// Nothing the posts replica stores has moved.
			return nil
		}

		/*
		 * The current avatar state travels with the rename. A cached PostRow has
		 * to know whether to draw a picture or an initial, and it cannot ask: the
		 * bytes live here, not in the posts service. Publishing only the username
		 * would leave a cached row that still believes the old picture state.
		 */
		hasAvatar, avatarAt := avatarStateOf(updatedUser)
		return publishUserUpdated(ctx, q, payload.ID, username, hasAvatar, avatarAt)
	})
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperr.New(apperr.NotFound, userNotFound)
		}
		if errdb.ErrorCode(err) == errdb.UniqueViolation {
			return nil, apperr.New(apperr.AlreadyExists, conflictMessage(err))
		}
		return nil, apperr.New(apperr.Internal, "error to update user: %v", err)
	}

	return &updatedUser, nil
}

// SetUserAvatar replaces the stored avatar after checking the bytes are an image
// of an acceptable size.
//
// The checks are here rather than only in the gateway because the gRPC method is
// reachable directly, and a second caller that skipped the client-side
// validation would otherwise be able to store an unbounded or non-image blob.
func (s *Service) SetUserAvatar(ctx context.Context, req *pb.SetUserAvatarReq, payload *token.Payload) (*db_store.User, error) {
	data := req.GetData()
	if len(data) < minAvatarBytes {
		return nil, apperr.New(apperr.InvalidArgument, "avatar image is empty or truncated")
	}
	if len(data) > maxAvatarBytes {
		return nil, apperr.New(apperr.InvalidArgument,
			"avatar must be smaller than %d KB", maxAvatarBytes/1024)
	}
	if _, ok := detectImageContentType(data); !ok {
		return nil, apperr.New(apperr.InvalidArgument,
			"avatar must be a PNG, JPEG, GIF or WebP image")
	}

	/*
	 * The write and the event commit together, so the posts service can never be
	 * told about an avatar that the source of truth does not have -- or fail to be
	 * told about one it does.
	 */
	var updated db_store.User
	err := s.store.ExecTx(ctx, func(q *db_store.Queries) error {
		row, err := q.SetUserAvatar(ctx, db_store.SetUserAvatarParams{
			ID:     payload.ID,
			Avatar: data,
		})
		if err != nil {
			return err
		}
		updated = row

		hasAvatar, avatarAt := avatarStateOf(row)
		return publishUserUpdated(ctx, q, payload.ID, row.Username, hasAvatar, avatarAt)
	})
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperr.New(apperr.NotFound, userNotFound)
		}
		// The CHECK constraint is the backstop for a size that slipped past the
		// check above; a constraint violation is a bad request, not a fault.
		if errdb.ErrorCode(err) == errdb.CheckViolation {
			return nil, apperr.New(apperr.InvalidArgument, "avatar is too large")
		}
		return nil, apperr.New(apperr.Internal, "error to set avatar: %v", err)
	}

	return &updated, nil
}

func (s *Service) RemoveUserAvatar(ctx context.Context, payload *token.Payload) (*db_store.User, error) {
	var updated db_store.User
	err := s.store.ExecTx(ctx, func(q *db_store.Queries) error {
		row, err := q.RemoveUserAvatar(ctx, payload.ID)
		if err != nil {
			return err
		}
		updated = row

		// has_avatar false, no timestamp: the replica drops back to initials.
		return publishUserUpdated(ctx, q, payload.ID, row.Username, false, nil)
	})
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperr.New(apperr.NotFound, userNotFound)
		}
		return nil, apperr.New(apperr.Internal, "error to remove avatar: %v", err)
	}
	return &updated, nil
}

// GetUserAvatar reads a member's avatar for anyone, not just the owner.
//
// A member with no avatar is not an error: it returns an empty payload, so the
// caller renders initials instead of treating a blank avatar as a failure. Only
// an id that matches no member at all is NotFound.
func (s *Service) GetUserAvatar(ctx context.Context, id string) (*pb.AvatarRes, error) {
	userID, err := uuid.Parse(id)
	if err != nil {
		// A malformed id is a client bug, and reporting it as "no such user"
		// would send the caller looking for a member who exists.
		return nil, apperr.New(apperr.InvalidArgument, "invalid user id")
	}

	row, err := s.store.GetUserAvatar(ctx, userID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperr.New(apperr.NotFound, userNotFound)
		}
		return nil, apperr.New(apperr.Internal, "error to get avatar: %v", err)
	}

	res := &pb.AvatarRes{}
	if row.Avatar != nil {
		res.Data = row.Avatar
	}
	if row.AvatarUpdatedAt.Valid {
		res.UpdatedAt = row.AvatarUpdatedAt.Time.UnixMilli()
	}
	return res, nil
}
