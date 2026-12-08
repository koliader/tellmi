package rabbitmq

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"

	apperr "github.com/koliader/tellmi-sdk/errors"
	sdkrabbitmq "github.com/koliader/tellmi-sdk/rabbitmq"
	"github.com/rs/zerolog/log"
)

// messageTimeout bounds the database and cache work for one event. A timed
// out event is not a permanent failure, so it is requeued and retried.
const messageTimeout = 30 * time.Second

// classify decides whether a handler failure is permanent (reject, no
// requeue) or transient (requeue). Duplicate/missing-user outcomes from the
// idempotent services are permanent: retrying them can never succeed.
func classify(err error) error {
	switch apperr.CodeOf(err) {
	case apperr.AlreadyExists, apperr.NotFound, apperr.InvalidArgument, apperr.PermissionDenied:
		return fmt.Errorf("%w: %v", sdkrabbitmq.ErrReject, err)
	default:
		return err
	}
}

func ConsumeUpdateUser(ctx context.Context, client *sdkrabbitmq.Client, handler func(ctx context.Context, req sdkrabbitmq.UserUpdated) error) error {
	return client.Consume(ctx, sdkrabbitmq.UserUpdatedQueue, func(ctx context.Context, body []byte) error {
		var messageBody sdkrabbitmq.UserUpdated
		if err := json.Unmarshal(body, &messageBody); err != nil {
			return fmt.Errorf("%w: %v", sdkrabbitmq.ErrReject, err)
		}
		ctx, cancel := context.WithTimeout(ctx, messageTimeout)
		defer cancel()
		if err := handler(ctx, messageBody); err != nil {
			return classify(err)
		}
		log.Info().Ctx(ctx).Msg("user updated in posts successfully")
		return nil
	})
}

func ConsumeUserCreated(ctx context.Context, client *sdkrabbitmq.Client, handler func(ctx context.Context, req sdkrabbitmq.UserCreated) error) error {
	return client.Consume(ctx, sdkrabbitmq.UserCreatedQueue, func(ctx context.Context, body []byte) error {
		var messageBody sdkrabbitmq.UserCreated
		if err := json.Unmarshal(body, &messageBody); err != nil {
			return fmt.Errorf("%w: %v", sdkrabbitmq.ErrReject, err)
		}
		ctx, cancel := context.WithTimeout(ctx, messageTimeout)
		defer cancel()
		if err := handler(ctx, messageBody); err != nil {
			return classify(err)
		}
		log.Info().Ctx(ctx).Msg("user created event processed in posts successfully")
		return nil
	})
}

// UsersService applies user events to the posts service's copy of each member.
type UsersService interface {
	CreateUser(ctx context.Context, req *sdkrabbitmq.UserCreated) (*db.User, error)
	UpdateUser(ctx context.Context, req *sdkrabbitmq.UserUpdated) (*db.User, error)
}

// Consumer feeds the users service's events into the posts service.
type Consumer struct {
	client *sdkrabbitmq.Client
	users  UsersService
}

func NewConsumer(client *sdkrabbitmq.Client, users UsersService) *Consumer {
	return &Consumer{client: client, users: users}
}

func (c *Consumer) ConsumeUserUpdated(ctx context.Context) error {
	return ConsumeUpdateUser(ctx, c.client, func(ctx context.Context, req sdkrabbitmq.UserUpdated) error {
		log.Info().Msgf("received update user: %s -> %s", req.ID, req.NewUsername)
		user, err := c.users.UpdateUser(ctx, &req)
		if err != nil {
			log.Info().Msgf("error to update user: %v", err)
			return err
		}
		log.Info().Msgf("user updated: %v:%s", user.ID, user.Username)
		return nil
	})
}

func (c *Consumer) ConsumeUserCreated(ctx context.Context) error {
	return ConsumeUserCreated(ctx, c.client, func(ctx context.Context, req sdkrabbitmq.UserCreated) error {
		log.Info().Msgf("received user created: id=%s username=%s", req.ID, req.Username)
		user, err := c.users.CreateUser(ctx, &req)
		if err != nil {
			log.Info().Msgf("error to create user: %v", err)
			return err
		}

		log.Info().Msgf("user created: username=%s id=%v", user.Username, user.ID)
		return nil
	})
}
