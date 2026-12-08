package users_service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/koliader/tellmi-sdk/errors/db"
	"github.com/koliader/tellmi-sdk/errors/service"
	"github.com/koliader/tellmi-sdk/otel"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
	"github.com/koliader/tellmi-sdk/rabbitmq"
	"github.com/koliader/tellmi-sdk/token"
	"github.com/koliader/tellmi-users/internal/service/password"
	db_store "github.com/koliader/tellmi-users/internal/store/db/sqlc"
	"github.com/rs/zerolog/log"
)

const (
	authError     = "invalid login or password"
	userNotFound  = "user not found"
	alreadyExists = "user with this username already exists"

	// Deliberately distinct from alreadyExists, because the member needs to be
	// told *which* field is the problem. Reporting "that username is taken" when
	// it is their address that collides is a support ticket, not a fixable form
	// error, and the two have different fixes.
	emailTaken = "an account already uses this email address"

	aggregateTypeUser = "user"
	eventTypeCreated  = "userCreated"
	eventTypeUpdated  = "userUpdated"

	// Matches users_bio_length_check in the migration, so the database remains
	// the backstop and this is the error the member actually reads.
	maxBioLength = 500

	// Matches users_avatar_size_check. The client downsamples to 256x256 before
	// uploading, so a real avatar is a small fraction of this; the cap bounds a
	// hostile request rather than describing a normal upload.
	maxAvatarBytes = 512 * 1024

	// Far below any real avatar, so an empty or truncated upload is rejected
	// instead of being stored as a broken image that renders as a missing file.
	minAvatarBytes = 64
)

type tokenPair struct {
	accessToken  string
	refreshToken string
}

func stringPtr(s string) *string {
	return &s
}

// avatarStateOf reads the two fields the posts service mirrors, so the two
// services cannot disagree about what "has an avatar" means.
func avatarStateOf(user db_store.User) (bool, *time.Time) {
	if !user.AvatarUpdatedAt.Valid {
		return false, nil
	}
	at := user.AvatarUpdatedAt.Time
	return true, &at
}

// publishUserUpdated writes the outbox row the posts service consumes.
//
// Takes the queries rather than the store so the caller can commit the event in
// the same transaction as the change it describes: an event that committed
// separately could be delivered before the row it refers to, and the replica
// would then cache a member state that never existed.
func publishUserUpdated(
	ctx context.Context,
	q *db_store.Queries,
	id uuid.UUID,
	username string,
	hasAvatar bool,
	avatarUpdatedAt *time.Time,
) error {
	msgBody, err := json.Marshal(rabbitmq.UserUpdated{
		ID:              id,
		NewUsername:     username,
		HasAvatar:       hasAvatar,
		AvatarUpdatedAt: avatarUpdatedAt,
	})
	if err != nil {
		return err
	}

	_, err = q.InsertOutboxEvent(ctx, db_store.InsertOutboxEventParams{
		AggregateType: aggregateTypeUser,
		AggregateID:   id,
		EventType:     eventTypeUpdated,
		Payload:       msgBody,
		TraceContext:  stringPtr(otel.InjectTraceContext(ctx)),
	})
	return err
}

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

func (s *Service) createTokenPair(ctx context.Context, q *db_store.Queries, user db_store.User) (*tokenPair, error) {
	accessToken, err := s.tokenMaker.CreateToken(user.ID, user.Role, s.accessTokenDuration)
	if err != nil {
		return nil, errsvc.ErrorResponse(codes.Internal, "error to generate access token: %v", err)
	}

	refreshToken, err := s.tokenMaker.CreateToken(user.ID, user.Role, s.refreshTokenDuration)
	if err != nil {
		return nil, errsvc.ErrorResponse(codes.Internal, "error to generate refresh token: %v", err)
	}

	_, err = q.CreateRefreshToken(ctx, db_store.CreateRefreshTokenParams{
		Token:     refreshToken,
		Username:  user.Username,
		ExpiresAt: time.Now().Add(s.refreshTokenDuration),
	})
	if err != nil {
		return nil, errsvc.ErrorResponse(codes.Internal, "error to save refresh token: %v", err)
	}

	return &tokenPair{accessToken: accessToken, refreshToken: refreshToken}, nil
}

func (s *Service) Register(ctx context.Context, req *pb.RegisterReq) (*pb.AuthRes, error) {
	hashPassword, err := password.HashPassword(ctx, req.GetPassword())
	if err != nil {
		return nil, errsvc.ErrorResponse(codes.Internal, "error to hash password: %v", err)
	}

	arg := db_store.CreateUserParams{
		Password: hashPassword,
		Username: req.GetUsername(),
	}

	// Email is optional: accounts created before it was collected have none,
	// so an empty value is stored as NULL rather than "".
	if email := req.GetEmail(); email != "" {
		arg.Email = stringPtr(email)
	}

	var (
		user   db_store.User
		tokens *tokenPair
	)

	err = s.store.ExecTx(ctx, func(q *db_store.Queries) error {
		user, err = q.CreateUser(ctx, arg)
		if err != nil {
			return err
		}

		tokens, err = s.createTokenPair(ctx, q, user)
		if err != nil {
			return err
		}

		msgBody, err := json.Marshal(rabbitmq.UserCreated{ID: user.ID, Username: user.Username})
		if err != nil {
			return err
		}

		_, err = q.InsertOutboxEvent(ctx, db_store.InsertOutboxEventParams{
			AggregateType: aggregateTypeUser,
			AggregateID:   user.ID,
			EventType:     eventTypeCreated,
			Payload:       msgBody,
			TraceContext:  stringPtr(otel.InjectTraceContext(ctx)),
		})
		return err
	})
	if err != nil {
		if errdb.ErrorCode(err) == errdb.UniqueViolation {
			return nil, errsvc.ErrorResponse(codes.AlreadyExists, conflictMessage(err))
		}
		if _, ok := status.FromError(err); ok {
			return nil, err
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to create a user: %v", err)
	}

	return &pb.AuthRes{
		AccessToken:  tokens.accessToken,
		RefreshToken: tokens.refreshToken,
	}, nil
}

func (s *Service) Login(ctx context.Context, req *pb.LoginReq) (*pb.AuthRes, error) {
	user, err := s.store.GetUserByUsername(ctx, req.GetUsername())
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, errsvc.AuthError(fmt.Errorf("%v", authError))
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to get user: %v", err)
	}

	err = password.CheckPassword(ctx, user.Password, req.GetPassword())
	if err != nil {
		return nil, errsvc.AuthError(fmt.Errorf("%v", authError))
	}

	// A blocked account keeps its password but may not obtain new tokens.
	if user.IsBlocked {
		return nil, errsvc.ErrorResponse(
			codes.PermissionDenied,
			"this account has been blocked",
		)
	}

	// if password.NeedsRehash(user.Password) {
	// 	// Re-hashing costs a full argon2 pass, so run it off the login
	// 	// critical path. The update is idempotent; a concurrent login for the
	// 	// same user may trigger it again harmlessly.
	// 	go func(userID uuid.UUID, plain string) {
	// 		rehashed, err := password.HashPassword(context.Background(), plain)
	// 		if err != nil {
	// 			log.Warn().Err(err).Str("user_id", userID.String()).Msg("failed to re-hash password on login")
	// 			return
	// 		}
	// 		if err := s.store.UpdatePassword(context.Background(), userID, rehashed); err != nil {
	// 			log.Warn().Err(err).Str("user_id", userID.String()).Msg("failed to persist re-hashed password on login")
	// 		}
	// 	}(user.ID, req.GetPassword())
	// }

	var tokens *tokenPair
	err = s.store.ExecTx(ctx, func(q *db_store.Queries) error {
		tokens, err = s.createTokenPair(ctx, q, user)
		return err
	})
	if err != nil {
		if _, ok := status.FromError(err); ok {
			return nil, err
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to generate tokens: %v", err)
	}

	return &pb.AuthRes{
		AccessToken:  tokens.accessToken,
		RefreshToken: tokens.refreshToken,
	}, nil
}

func (s *Service) Refresh(ctx context.Context, req *pb.RefreshReq) (*pb.RefreshRes, error) {
	refreshPayload, err := s.tokenMaker.VerifyToken(req.GetRefreshToken())
	if err != nil {
		return nil, errsvc.AuthError(fmt.Errorf("invalid refresh token"))
	}

	refreshToken, err := s.store.GetRefreshToken(ctx, req.GetRefreshToken())
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, errsvc.AuthError(fmt.Errorf("refresh token not found"))
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to get refresh token: %v", err)
	}

	if time.Now().After(refreshToken.ExpiresAt) {
		s.store.DeleteRefreshToken(ctx, req.GetRefreshToken())
		return nil, errsvc.AuthError(fmt.Errorf("refresh token expired"))
	}

	user, err := s.store.GetUserById(ctx, refreshPayload.ID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, errsvc.AuthError(fmt.Errorf("user not found"))
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to get user: %v", err)
	}

	// Blocking revokes the stored refresh tokens, so this only triggers for an
	// account blocked while a request was already in flight.
	if user.IsBlocked {
		return nil, errsvc.ErrorResponse(
			codes.PermissionDenied,
			"this account has been blocked",
		)
	}

	var tokens *tokenPair
	err = s.store.ExecTx(ctx, func(q *db_store.Queries) error {
		if err := q.DeleteRefreshToken(ctx, req.GetRefreshToken()); err != nil {
			return err
		}
		tokens, err = s.createTokenPair(ctx, q, user)
		return err
	})
	if err != nil {
		if _, ok := status.FromError(err); ok {
			return nil, err
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to refresh tokens: %v", err)
	}

	return &pb.RefreshRes{
		AccessToken:  tokens.accessToken,
		RefreshToken: tokens.refreshToken,
	}, nil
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
		return nil, errsvc.ErrorResponse(codes.InvalidArgument, "invalid UUID")
	}

	user, err := s.store.GetUserById(ctx, id)
	if err != nil {
		if err == pgx.ErrNoRows {
			// NotFound rather than the AuthError GetUserById returns: a login
			// failure should not read as "not signed in", and a profile page for
			// a member who does not exist is a plain 404.
			return nil, errsvc.ErrorResponse(codes.NotFound, userNotFound)
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to get user: %v", err)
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

func (s *Service) GetUserById(ctx context.Context, req *pb.IdReq) (*db_store.User, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, errsvc.ErrorResponse(codes.InvalidArgument, "invalid UUID")
	}
	user, err := s.store.GetUserById(ctx, id)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, errsvc.AuthError(fmt.Errorf("%v", userNotFound))
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to get user: %v", err)
	}
	return &user, nil
}

func (s *Service) GetMe(ctx context.Context, payload *token.Payload) (*db_store.User, error) {
	user, err := s.store.GetUserById(ctx, payload.ID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, errsvc.AuthError(fmt.Errorf("%v", userNotFound))
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to get user")
	}
	return &user, nil
}

func (s *Service) ListUsers(ctx context.Context) (*[]db_store.User, error) {
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, errsvc.ErrorResponse(codes.Internal, "error to list users: %v", err)
	}
	return &users, nil
}

// SetUserBlocked blocks or unblocks an account. Administrators only; the gRPC
// layer authorises the role before reaching here.
//
// Blocking also revokes the account's refresh tokens, so the long-lived
// sessions cannot be renewed and the account is locked out once its current
// access token expires.
func (s *Service) SetUserBlocked(
	ctx context.Context,
	req *pb.SetUserBlockedReq,
	payload *token.Payload,
) (*db_store.User, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, errsvc.ErrorResponse(codes.InvalidArgument, "invalid user id")
	}

	// An admin must not be able to lock themselves out of the dashboard.
	if id == payload.ID && req.GetIsBlocked() {
		return nil, errsvc.ErrorResponse(
			codes.InvalidArgument,
			"you cannot block your own account",
		)
	}

	var (
		updatedUser   db_store.User
		revokedTokens int
	)
	err = s.store.ExecTx(ctx, func(q *db_store.Queries) error {
		updated, err := q.SetUserBlocked(ctx, db_store.SetUserBlockedParams{
			ID:        id,
			IsBlocked: req.GetIsBlocked(),
		})
		if err != nil {
			return err
		}
		updatedUser = updated

		if req.GetIsBlocked() {
			affected, err := q.DeleteRefreshTokensByUserId(ctx, id)
			if err != nil {
				return err
			}
			revokedTokens = int(affected)
		}

		return nil
	})
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, errsvc.ErrorResponse(codes.NotFound, userNotFound)
		}
		if errdb.ErrorCode(err) == errdb.ForeignKeyViolation {
			return nil, errsvc.ErrorResponse(codes.NotFound, userNotFound)
		}
		if _, ok := status.FromError(err); ok {
			return nil, err
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to update user: %v", err)
	}

	log.Info().
		Str("user_id", id.String()).
		Bool("is_blocked", req.GetIsBlocked()).
		Int("revoked_sessions", revokedTokens).
		Msg("user blocked state changed")

	return &updatedUser, nil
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
		return nil, errsvc.ErrorResponse(codes.InvalidArgument,
			"username must be between 3 and 32 characters")
	}

	bio := strings.TrimSpace(req.GetBio())
	if len([]rune(bio)) > maxBioLength {
		// Counted in runes, not bytes: a bio of 200 emoji is 800 bytes but reads
		// as 200 characters, and rejecting it against a character limit the
		// author can see would be baffling.
		return nil, errsvc.ErrorResponse(codes.InvalidArgument,
			"bio must be at most %d characters", maxBioLength)
	}

	// Read first so the replica only hears about a change it needs to make. An
	// email or bio edit must not invalidate the posts cache, which is keyed on
	// denormalised user rows: publishing an event for a rename that did not
	// happen would drop the whole feed cache for no reason.
	current, err := s.store.GetUserById(ctx, payload.ID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, errsvc.ErrorResponse(codes.NotFound, userNotFound)
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to get user: %v", err)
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
			return nil, errsvc.ErrorResponse(codes.NotFound, userNotFound)
		}
		if errdb.ErrorCode(err) == errdb.UniqueViolation {
			return nil, errsvc.ErrorResponse(codes.AlreadyExists, conflictMessage(err))
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to update user: %v", err)
	}

	return &updatedUser, nil
}

// conflictMessage names the field that collided, by constraint.
//
// A unique violation does not say which index it came from, and users has two:
// the username key and a partial unique index on lower(email). Reporting a taken
// email as a taken username sends someone to edit the one field that was fine.
//
// Reading the constraint is exact where inferring is not. An earlier version
// guessed from whether the email had changed, which is right for a profile edit
// but wrong on registration -- there every field is new, so a duplicate address
// was reported as a duplicate username every time.
func conflictMessage(err error) string {
	if errdb.ConstraintName(err) == "users_email_key" {
		return emailTaken
	}
	return alreadyExists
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
		return nil, errsvc.ErrorResponse(codes.InvalidArgument, "avatar image is empty or truncated")
	}
	if len(data) > maxAvatarBytes {
		return nil, errsvc.ErrorResponse(codes.InvalidArgument,
			"avatar must be smaller than %d KB", maxAvatarBytes/1024)
	}
	if _, ok := detectImageContentType(data); !ok {
		return nil, errsvc.ErrorResponse(codes.InvalidArgument,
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
			return nil, errsvc.ErrorResponse(codes.NotFound, userNotFound)
		}
		// The CHECK constraint is the backstop for a size that slipped past the
		// check above; a constraint violation is a bad request, not a fault.
		if errdb.ErrorCode(err) == errdb.CheckViolation {
			return nil, errsvc.ErrorResponse(codes.InvalidArgument, "avatar is too large")
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to set avatar: %v", err)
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
			return nil, errsvc.ErrorResponse(codes.NotFound, userNotFound)
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to remove avatar: %v", err)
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
		return nil, errsvc.ErrorResponse(codes.InvalidArgument, "invalid user id")
	}

	row, err := s.store.GetUserAvatar(ctx, userID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, errsvc.ErrorResponse(codes.NotFound, userNotFound)
		}
		return nil, errsvc.ErrorResponse(codes.Internal, "error to get avatar: %v", err)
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
