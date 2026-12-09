package rabbitmq

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rabbitmq/amqp091-go"
)

const (
	defaultHeartbeat        = 10 * time.Second
	reconnectBackoffInitial = 500 * time.Millisecond
	reconnectBackoffMax     = 10 * time.Second
)

var defaultRetryDelays = []time.Duration{
	5 * time.Second,
	30 * time.Second,
	2 * time.Minute,
	10 * time.Minute,
}

type Client struct {
	mu       sync.Mutex
	conn     *amqp091.Connection
	ch       *amqp091.Channel
	confirms <-chan amqp091.Confirmation
	sendMu   sync.Mutex
	url      string
	config   amqp091.Config

	retryDelays []time.Duration
	declared    map[string]queueSpec

	closing atomic.Bool
	done    chan struct{}
	wg      sync.WaitGroup
}

type Option func(*Client)

func WithHeartbeat(interval time.Duration) Option {
	return func(c *Client) {
		c.config.Heartbeat = interval
	}
}

func WithConnectionTimeout(timeout time.Duration) Option {
	return func(c *Client) {
		c.config.Dial = amqp091.DefaultDial(timeout)
	}
}

// WithRetryDelays configures the tiered retry schedule applied to transiently
// failing messages. Each delay maps to a dedicated retry queue; a message that
// keeps failing is dead-lettered to the DLQ once it has passed every tier.
func WithRetryDelays(delays []time.Duration) Option {
	return func(c *Client) {
		if len(delays) > 0 {
			c.retryDelays = append([]time.Duration(nil), delays...)
		}
	}
}

func NewClient(url string, opts ...Option) (*Client, error) {
	c := &Client{
		url:         url,
		config:      amqp091.Config{Heartbeat: defaultHeartbeat},
		retryDelays: append([]time.Duration(nil), defaultRetryDelays...),
		declared:    make(map[string]queueSpec),
		done:        make(chan struct{}),
	}
	for _, opt := range opts {
		opt(c)
	}

	if err := c.connect(); err != nil {
		return nil, fmt.Errorf("error connecting to RabbitMQ: %w", err)
	}

	c.wg.Add(1)
	go c.reconnectLoop()

	return c, nil
}

func (c *Client) IsReady() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn != nil && !c.conn.IsClosed() && c.ch != nil && !c.ch.IsClosed()
}

func (c *Client) Close() error {
	if c == nil {
		return nil
	}
	if !c.closing.Swap(true) {
		close(c.done)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	var err error
	if c.ch != nil {
		if closeErr := c.ch.Close(); closeErr != nil {
			err = fmt.Errorf("error closing RabbitMQ channel: %w", closeErr)
		}
	}
	if c.conn != nil {
		if closeErr := c.conn.Close(); closeErr != nil {
			if err != nil {
				err = fmt.Errorf("%v; error closing RabbitMQ connection: %w", err, closeErr)
			} else {
				err = fmt.Errorf("error closing RabbitMQ connection: %w", closeErr)
			}
		}
	}
	return err
}
