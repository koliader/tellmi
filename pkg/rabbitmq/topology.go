package rabbitmq

import (
	"fmt"
	"time"

	"github.com/rabbitmq/amqp091-go"
)

var UserUpdatedQueue = "updateUser"
var UserCreatedQueue = "userCreated"

const (
	dlqSuffix   = ".dlq"
	dlxSuffix   = ".dlx"
	retrySuffix = ".retry"

	retryCountHeader = "x-retry-count"
)

type queueSpec struct {
	kind   string // "main" or "retry"
	ttl    time.Duration
	target string // retry queues dead-letter back to their main queue
}

func (c *Client) declareQueueWithDlq(ch *amqp091.Channel, queueName string) error {
	dlxName := queueName + dlxSuffix
	dlqName := queueName + dlqSuffix

	if err := ch.ExchangeDeclare(dlxName, "fanout", true, false, false, false, nil); err != nil {
		return fmt.Errorf("error declaring dead-letter exchange: %w", err)
	}
	if _, err := ch.QueueDeclare(dlqName, true, false, false, false, nil); err != nil {
		return fmt.Errorf("error declaring dead-letter queue: %w", err)
	}
	if err := ch.QueueBind(dlqName, queueName, dlxName, false, nil); err != nil {
		return fmt.Errorf("error binding dead-letter queue: %w", err)
	}

	args := amqp091.Table{"x-dead-letter-exchange": dlxName}
	if _, err := ch.QueueDeclare(queueName, true, false, false, false, args); err != nil {
		return fmt.Errorf("error declaring queue on RabbitMQ: %w", err)
	}
	return nil
}

func (c *Client) declareRetryQueue(ch *amqp091.Channel, mainQueue, retryQueue string, ttl time.Duration) error {
	args := amqp091.Table{
		"x-message-ttl":             int32(ttl / time.Millisecond),
		"x-dead-letter-exchange":    "",
		"x-dead-letter-routing-key": mainQueue,
	}
	if _, err := ch.QueueDeclare(retryQueue, true, false, false, false, args); err != nil {
		return fmt.Errorf("error declaring retry queue: %w", err)
	}
	return nil
}

func (c *Client) DeclareQueue(queueName string) error {
	if c == nil {
		return fmt.Errorf("rabbitmq client is nil")
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.declared[queueName]; ok {
		return nil
	}
	if c.ch == nil {
		return fmt.Errorf("rabbitmq channel is nil")
	}
	if err := c.declareQueueWithDlq(c.ch, queueName); err != nil {
		return err
	}
	c.declared[queueName] = queueSpec{kind: "main"}

	// declare the tiered retry queues for this queue so the topology is stable
	for _, delay := range c.retryDelays {
		rq := retryQueueName(queueName, delay)
		if _, ok := c.declared[rq]; ok {
			continue
		}
		if err := c.declareRetryQueue(c.ch, queueName, rq, delay); err != nil {
			return err
		}
		c.declared[rq] = queueSpec{kind: "retry", ttl: delay, target: queueName}
	}
	return nil
}

func retryQueueName(queue string, delay time.Duration) string {
	return fmt.Sprintf("%s%s.%s", queue, retrySuffix, formatDuration(delay))
}

func formatDuration(d time.Duration) string {
	switch {
	case d%time.Hour == 0:
		return fmt.Sprintf("%dh", int(d/time.Hour))
	case d%time.Minute == 0:
		return fmt.Sprintf("%dm", int(d/time.Minute))
	case d%time.Second == 0:
		return fmt.Sprintf("%ds", int(d/time.Second))
	default:
		return d.String()
	}
}
