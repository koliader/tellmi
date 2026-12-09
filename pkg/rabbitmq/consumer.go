package rabbitmq

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/rabbitmq/amqp091-go"
	"github.com/rs/zerolog/log"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

var ErrReject = errors.New("reject rabbitmq message")

func (c *Client) Consume(ctx context.Context, queueName string, handler func(context.Context, []byte) error) error {
	if c == nil {
		return fmt.Errorf("rabbitmq client is nil")
	}
	if err := c.DeclareQueue(queueName); err != nil {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		conn, err := c.readyConnection(ctx) // waiting for live connection
		if err != nil {
			return err
		}

		// each consumer gets its own channel; sharing one channel across
		// consumers races Qos/Consume and triggers 503 "unexpected command"
		ch, err := conn.Channel()
		if err != nil {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(200 * time.Millisecond):
			}
			continue
		}

		if err := ch.Qos(1, 0, false); err != nil { // 1 message on handle
			_ = ch.Close() // the channel is being abandoned either way
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(200 * time.Millisecond):
			}
			continue
		}

		msgs, err := ch.Consume(queueName, "", false, false, false, false, nil)
		if err != nil {
			_ = ch.Close() // the channel is being abandoned either way
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(200 * time.Millisecond):
			}
			continue
		}

		for {
			select {
			case <-ctx.Done():
				_ = ch.Close() // the channel is being abandoned either way
				return ctx.Err()
			case delivery, ok := <-msgs:
				if !ok {
					_ = ch.Close() // the channel is being abandoned either way
					goto resubscribe
				}
				c.handleDelivery(ctx, delivery, handler)
			}
		}

	resubscribe:
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (c *Client) handleDelivery(ctx context.Context, delivery amqp091.Delivery, handler func(context.Context, []byte) error) {
	// continue the trace started by the producer into this consumer
	msgCtx := otel.GetTextMapPropagator().Extract(ctx, headersCarrier(delivery.Headers))
	_, span := otel.Tracer("tellmi-sdk/rabbitmq").Start(msgCtx, "rabbitmq.consume "+delivery.RoutingKey, trace.WithSpanKind(trace.SpanKindConsumer))
	defer span.End()
	if sc := trace.SpanContextFromContext(msgCtx); sc.IsValid() {
		span.SetAttributes(
			attribute.String("messaging.message_id", delivery.MessageId),
			attribute.String("messaging.rabbitmq.routing_key", delivery.RoutingKey),
		)
	}
	msgCtx = trace.ContextWithSpan(msgCtx, span)

	err := handler(msgCtx, delivery.Body)
	switch {
	case err == nil:
		if ackErr := delivery.Ack(false); ackErr != nil {
			log.Error().Err(ackErr).Str("message_id", delivery.MessageId).Str("queue", delivery.RoutingKey).
				Msg("rabbitmq: failed to ack message")
		}
	case errors.Is(err, ErrReject):
		// permanent failure: reject without requeue, broker routes it to the DLQ
		if nackErr := delivery.Nack(false, false); nackErr != nil {
			log.Error().Err(nackErr).Str("message_id", delivery.MessageId).Str("queue", delivery.RoutingKey).
				Msg("rabbitmq: failed to reject message")
		}
	default:
		c.retryOrDeadLetter(ctx, delivery)
	}
}

func (c *Client) retryOrDeadLetter(ctx context.Context, delivery amqp091.Delivery) {
	attempt := retryCount(delivery.Headers)
	if attempt >= len(c.retryDelays) {
		log.Warn().Str("message_id", delivery.MessageId).Str("queue", delivery.RoutingKey).
			Int("retries", attempt).Msg("rabbitmq: message exceeded retry tiers, dead-lettering")
		if nackErr := delivery.Nack(false, false); nackErr != nil {
			log.Error().Err(nackErr).Str("message_id", delivery.MessageId).Str("queue", delivery.RoutingKey).
				Msg("rabbitmq: failed to dead-letter message")
		}
		return
	}

	retryQueue := retryQueueName(delivery.RoutingKey, c.retryDelays[attempt])
	if err := c.publishConfirmed(ctx, retryQueue, amqp091.Publishing{
		ContentType:  delivery.ContentType,
		DeliveryMode: delivery.DeliveryMode,
		MessageId:    delivery.MessageId,
		Timestamp:    delivery.Timestamp,
		Headers:      withRetryCount(delivery.Headers, attempt+1),
		Body:         delivery.Body,
	}); err != nil {
		// Publish failed: do not ack the original. Requeue it so the broker
		// redelivers it later instead of stalling this consumer (QoS 1).
		log.Error().Err(err).Str("message_id", delivery.MessageId).Str("queue", retryQueue).
			Msg("rabbitmq: failed to publish message to retry queue")
		if nackErr := delivery.Nack(false, true); nackErr != nil {
			log.Error().Err(nackErr).Str("message_id", delivery.MessageId).Str("queue", delivery.RoutingKey).
				Msg("rabbitmq: failed to requeue message")
		}
		return
	}

	// retry copy is safely in the retry queue: only now ack the original
	if ackErr := delivery.Ack(false); ackErr != nil {
		log.Error().Err(ackErr).Str("message_id", delivery.MessageId).Str("queue", delivery.RoutingKey).
			Msg("rabbitmq: failed to ack message after retry")
	}
}

// withRetryCount returns a copy of headers with x-retry-count bumped to count.
func withRetryCount(headers amqp091.Table, count int) amqp091.Table {
	out := make(amqp091.Table, len(headers)+1)
	maps.Copy(out, headers)
	out[retryCountHeader] = int32(count)
	return out
}

// retryCount reads the x-retry-count header, defaulting to 0 for messages that
// have never been retried.
func retryCount(headers amqp091.Table) int {
	v, ok := headers[retryCountHeader]
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}
