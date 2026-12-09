package posts_client

import (
	"fmt"
	"sync"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/koliader/tellmi-sdk/proto/pb"
)

// Client talks to the posts gRPC service over one connection, opened on the
// first call and shared by every call after it.
type Client struct {
	serviceAddress string

	once   sync.Once
	conn   *grpc.ClientConn
	client pb.PostsClient
	err    error
}

func NewClient(serviceAddress string) *Client {
	return &Client{
		serviceAddress: serviceAddress,
	}
}

func (c *Client) grpcClient() (pb.PostsClient, error) {
	c.once.Do(func() {
		conn, err := grpc.NewClient(c.serviceAddress,
			grpc.WithTransportCredentials(insecure.NewCredentials()),
			grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
			grpc.WithDefaultServiceConfig(`{"loadBalancingConfig": [{"round_robin": {}}]}`),
		)
		if err != nil {
			c.err = fmt.Errorf("connection to posts gRPC service failed: %v", err)
			return
		}
		c.conn = conn
		c.client = pb.NewPostsClient(conn)
	})
	return c.client, c.err
}

// Close releases the connection, if one was opened.
func (c *Client) Close() error {
	if c.conn == nil {
		return nil
	}
	return c.conn.Close()
}
