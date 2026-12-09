package rabbitmq

import (
	"context"
	"fmt"
	"time"

	"github.com/rabbitmq/amqp091-go"
	"github.com/rs/zerolog/log"
)

func (c *Client) connect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	conn, err := amqp091.DialConfig(c.url, c.config)
	if err != nil {
		return err
	}

	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close() // the connect error is what matters
		return err
	}

	for name, spec := range c.declared {
		var derr error
		switch spec.kind {
		case "main":
			derr = c.declareQueueWithDlq(ch, name)
		case "retry":
			derr = c.declareRetryQueue(ch, spec.target, name, spec.ttl)
		}
		if derr != nil {
			_ = conn.Close() // the connect error is what matters
			return fmt.Errorf("error re-declaring queue %s: %w", name, derr)
		}
	}

	if err := ch.Confirm(false); err != nil {
		_ = conn.Close() // the connect error is what matters
		return fmt.Errorf("error enabling publisher confirms: %w", err)
	}
	// Register a single long-lived confirmation listener here. Creating a new
	// NotifyPublish channel per publish fills up the previous listener's buffer
	// and stalls the confirmation fan-out for all later publishes.
	confirms := ch.NotifyPublish(make(chan amqp091.Confirmation, 1024))

	c.conn = conn
	c.ch = ch
	c.confirms = confirms
	return nil
}

func (c *Client) reconnectLoop() {
	defer c.wg.Done()

	for {
		c.mu.Lock()
		conn := c.conn
		c.mu.Unlock()

		if conn == nil {
			select {
			case <-c.done:
				return
			case <-time.After(100 * time.Millisecond):
			}
			continue
		}

		closed := conn.NotifyClose(make(chan *amqp091.Error, 1))
		select {
		case <-c.done:
			return
		case err := <-closed:
			log.Warn().Err(err).Msg("rabbitmq: connection lost, attempting reconnect")
		}

		backoff := reconnectBackoffInitial
		for {
			if c.closing.Load() {
				return
			}
			if err := c.connect(); err != nil {
				c.mu.Lock()
				c.conn = nil
				c.ch = nil
				c.mu.Unlock()
				log.Warn().Err(err).Dur("retry_in", backoff).Msg("rabbitmq: reconnect attempt failed")
				select {
				case <-c.done:
					return
				case <-time.After(backoff):
				}
				if backoff < reconnectBackoffMax {
					backoff *= 2
				}
				continue
			}
			log.Info().Msg("rabbitmq: reconnected")
			break
		}
	}
}

func (c *Client) readyConnection(ctx context.Context) (*amqp091.Connection, error) {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for {
		c.mu.Lock()
		conn := c.conn
		c.mu.Unlock()
		if conn != nil && !conn.IsClosed() {
			return conn, nil
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}
