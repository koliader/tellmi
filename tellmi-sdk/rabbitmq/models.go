package rabbitmq

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// UserUpdated tells the posts service that something about a member changed.
//
// Carries the username because a cached PostRow denormalises it, and the avatar
// state for the same reason: a cached row has to know whether to render a picture
// or an initial, and the posts service has no way to ask -- the bytes live in the
// users service. Only the metadata travels, never the image.
type UserUpdated struct {
	ID          uuid.UUID `json:"id"`
	NewUsername string    `json:"newUsername"`
	// Whether the member has an avatar, and when it last changed. The timestamp is
	// what the client uses to bust its cache, so it has to be carried rather than
	// re-derived.
	HasAvatar       bool       `json:"hasAvatar"`
	AvatarUpdatedAt *time.Time `json:"avatarUpdatedAt,omitempty"`
}

type UserCreated struct {
	ID       uuid.UUID `json:"id"`
	Username string    `json:"username"`
}

type MessageSender interface {
	SendMessage(ctx context.Context, queueName string, message []byte) error
}
