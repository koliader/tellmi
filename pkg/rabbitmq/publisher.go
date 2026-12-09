package rabbitmq

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
)

func (c *Client) SendMessage(ctx context.Context, queueName string, message []byte) error {
	if c == nil {
		return fmt.Errorf("rabbitmq client is nil")
	}
	if err := c.DeclareQueue(queueName); err != nil {
		return err
	}
	msg := amqp091.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp091.Persistent,
		MessageId:    uuid.New().String(),
		Timestamp:    time.Now(),
		Body:         message,
	}
	// propagate the trace context to consumers so the async flow stays in one trace
	msg.Headers = make(amqp091.Table)
	otel.GetTextMapPropagator().Inject(ctx, headersCarrier(msg.Headers))
	return c.publishConfirmed(ctx, queueName, msg)
}

func (c *Client) publishConfirmed(ctx context.Context, queueName string, msg amqp091.Publishing) error {
	// Serialize sends so the shared confirmation stream stays ordered per publish.
	c.sendMu.Lock()
	defer c.sendMu.Unlock()

	c.mu.Lock()
	ch := c.ch
	confirms := c.confirms
	c.mu.Unlock()
	if ch == nil || confirms == nil {
		return fmt.Errorf("rabbitmq channel is nil")
	}

	if err := ch.PublishWithContext(ctx, "", queueName, false, false, msg); err != nil {
		return fmt.Errorf("error publishing message to RabbitMQ: %w", err)
	}

	select {
	case <-ctx.Done():
		return fmt.Errorf("publisher confirm cancelled: %w", ctx.Err())
	case conf, ok := <-confirms:
		if !ok {
			return fmt.Errorf("publisher confirmation channel closed")
		}
		if !conf.Ack {
			return fmt.Errorf("broker rejected message %s", queueName)
		}
		return nil
	}
}

// headersCarrier adapts an amqp091.Table to the OTel propagation.TextMapCarrier
// interface so W3C trace context flows through RabbitMQ message headers.
type headersCarrier amqp091.Table

func (c headersCarrier) Get(key string) string {
	v, ok := amqp091.Table(c)[key]
	if !ok {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func (c headersCarrier) Set(key string, value string) {
	amqp091.Table(c)[key] = value
}

func (c headersCarrier) Keys() []string {
	out := make([]string, 0, len(c))
	for k := range c {
		out = append(out, k)
	}
	return out
}

var _ propagation.TextMapCarrier = headersCarrier(nil)
