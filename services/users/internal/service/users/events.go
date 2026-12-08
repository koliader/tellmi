package users_service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/koliader/tellmi-sdk/otel"
	"github.com/koliader/tellmi-sdk/rabbitmq"
	db_store "github.com/koliader/tellmi-users/internal/store/db/sqlc"
)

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
