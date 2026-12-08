package users_service

import (
	"time"

	errdb "github.com/koliader/tellmi-sdk/errors/db"
	"github.com/koliader/tellmi-sdk/token"
	db "github.com/koliader/tellmi-users/internal/store/db/sqlc"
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

type Service struct {
	tokenMaker           token.Maker
	accessTokenDuration  time.Duration
	refreshTokenDuration time.Duration
	store                db.Store
}

func NewService(tokenMaker token.Maker, accessDuration, refreshDuration time.Duration, store db.Store) (*Service, error) {
	return &Service{tokenMaker, accessDuration, refreshDuration, store}, nil
}
