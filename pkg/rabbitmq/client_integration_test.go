package rabbitmq

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/rabbitmq/amqp091-go"
	"github.com/stretchr/testify/require"
)

// These tests run against a real broker: set RBM_URL (for example
// amqp://guest:guest@localhost:5672/ from `make run`). Without it they skip.
func brokerURL(t *testing.T) string {
	t.Helper()
	u := os.Getenv("RBM_URL")
	if u == "" {
		t.Skip("RBM_URL is not set; skipping RabbitMQ integration test")
	}
	return u
}

// proxy forwards TCP to the broker and can cut every open connection at once,
// which looks to the client like the broker or the network going away.
type proxy struct {
	ln       net.Listener
	upstream string
	mu       sync.Mutex
	conns    map[net.Conn]struct{}
}

func startProxy(t *testing.T, upstream string) *proxy {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	p := &proxy{ln: ln, upstream: upstream, conns: map[net.Conn]struct{}{}}
	go p.serve()
	t.Cleanup(func() {
		_ = ln.Close()
		p.cut()
	})
	return p
}

func (p *proxy) serve() {
	for {
		client, err := p.ln.Accept()
		if err != nil {
			return
		}
		server, err := net.Dial("tcp", p.upstream)
		if err != nil {
			_ = client.Close()
			continue
		}
		p.track(client, server)
		go func() { _, _ = io.Copy(server, client); _ = server.Close() }()
		go func() { _, _ = io.Copy(client, server); _ = client.Close() }()
	}
}

func (p *proxy) track(conns ...net.Conn) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range conns {
		p.conns[c] = struct{}{}
	}
}

// cut resets every connection without an AMQP close handshake.
func (p *proxy) cut() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for c := range p.conns {
		if tc, ok := c.(*net.TCPConn); ok {
			_ = tc.SetLinger(0)
		}
		_ = c.Close()
	}
	p.conns = map[net.Conn]struct{}{}
}

// viaProxy rewrites the broker URL to go through the proxy.
func viaProxy(t *testing.T, raw string) (string, *proxy) {
	t.Helper()
	u, err := url.Parse(raw)
	require.NoError(t, err)
	p := startProxy(t, u.Host)
	u.Host = p.ln.Addr().String()
	return u.String(), p
}

func testQueue(t *testing.T, raw string, retryDelays []time.Duration) string {
	t.Helper()
	name := fmt.Sprintf("test.%s.%d", t.Name(), rand.Int63())
	t.Cleanup(func() {
		conn, err := amqp091.Dial(raw)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		ch, err := conn.Channel()
		if err != nil {
			return
		}
		defer func() { _ = ch.Close() }()
		for _, d := range retryDelays {
			_, _ = ch.QueueDelete(retryQueueName(name, d), false, false, false)
		}
		_, _ = ch.QueueDelete(name, false, false, false)
		_, _ = ch.QueueDelete(name+dlqSuffix, false, false, false)
		_ = ch.ExchangeDelete(name+dlxSuffix, false, false)
	})
	return name
}

func newTestClient(t *testing.T, raw string, opts ...Option) *Client {
	t.Helper()
	c, err := NewClient(raw, opts...)
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func consume(t *testing.T, c *Client, queue string, handler func([]byte) error) <-chan []byte {
	t.Helper()
	got := make(chan []byte, 16)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = c.Consume(ctx, queue, func(_ context.Context, body []byte) error {
			got <- body
			return handler(body)
		})
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return got
}

func receive(t *testing.T, got <-chan []byte, timeout time.Duration) string {
	t.Helper()
	select {
	case b := <-got:
		return string(b)
	case <-time.After(timeout):
		t.Fatalf("no message within %s", timeout)
		return ""
	}
}

func dlqDepth(t *testing.T, raw, queue string) int {
	t.Helper()
	conn, err := amqp091.Dial(raw)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	ch, err := conn.Channel()
	require.NoError(t, err)
	defer func() { _ = ch.Close() }()
	q, err := ch.QueueDeclarePassive(queue+dlqSuffix, true, false, false, false, nil)
	require.NoError(t, err)
	return q.Messages
}

func TestReconnectAfterConnectionLoss(t *testing.T) {
	raw := brokerURL(t)
	proxied, p := viaProxy(t, raw)
	queue := testQueue(t, raw, defaultRetryDelays)
	c := newTestClient(t, proxied)
	got := consume(t, c, queue, func([]byte) error { return nil })

	ctx := context.Background()
	require.NoError(t, c.SendMessage(ctx, queue, []byte("before")))
	require.Equal(t, "before", receive(t, got, 5*time.Second))

	p.cut()

	// Publishing fails until the client has reconnected, then succeeds and
	// the consumer, resubscribed on the new connection, receives it.
	require.Eventually(t, func() bool {
		sendCtx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		return c.SendMessage(sendCtx, queue, []byte("after")) == nil
	}, 20*time.Second, 200*time.Millisecond)
	// Delivery is at-least-once: if the ack for "before" was still in flight
	// when the connection was cut, the broker redelivers it first. Skip that
	// duplicate, but nothing else.
	msg := receive(t, got, 10*time.Second)
	if msg == "before" {
		msg = receive(t, got, 10*time.Second)
	}
	require.Equal(t, "after", msg)
	require.True(t, c.IsReady())

	select {
	case extra := <-got:
		t.Fatalf("unexpected extra delivery %q", extra)
	case <-time.After(500 * time.Millisecond):
	}
}

func TestTransientFailureRetriesThenDeadLetters(t *testing.T) {
	raw := brokerURL(t)
	delays := []time.Duration{100 * time.Millisecond, 200 * time.Millisecond}
	queue := testQueue(t, raw, delays)
	c := newTestClient(t, raw, WithRetryDelays(delays))
	got := consume(t, c, queue, func([]byte) error { return errors.New("transient") })

	require.NoError(t, c.SendMessage(context.Background(), queue, []byte("flaky")))

	// first delivery plus one per retry tier, then the DLQ
	for range 1 + len(delays) {
		require.Equal(t, "flaky", receive(t, got, 5*time.Second))
	}
	require.Eventually(t, func() bool { return dlqDepth(t, raw, queue) == 1 }, 5*time.Second, 100*time.Millisecond)
	select {
	case extra := <-got:
		t.Fatalf("delivered again after the last tier: %q", extra)
	case <-time.After(500 * time.Millisecond):
	}
}

func TestRejectGoesStraightToDeadLetter(t *testing.T) {
	raw := brokerURL(t)
	queue := testQueue(t, raw, defaultRetryDelays)
	c := newTestClient(t, raw)
	got := consume(t, c, queue, func([]byte) error { return ErrReject })

	require.NoError(t, c.SendMessage(context.Background(), queue, []byte("bad")))
	require.Equal(t, "bad", receive(t, got, 5*time.Second))
	require.Eventually(t, func() bool { return dlqDepth(t, raw, queue) == 1 }, 5*time.Second, 100*time.Millisecond)
}

func TestCloseStopsReconnectLoop(t *testing.T) {
	raw := brokerURL(t)
	c, err := NewClient(raw)
	require.NoError(t, err)
	require.True(t, c.IsReady())

	require.NoError(t, c.Close())
	stopped := make(chan struct{})
	go func() { c.wg.Wait(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("reconnect loop still running after Close")
	}
	require.False(t, c.IsReady())
}
