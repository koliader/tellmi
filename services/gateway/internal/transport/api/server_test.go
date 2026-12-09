package api

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/koliader/tellmi-gateway/internal/config"
	"github.com/koliader/tellmi-sdk/proto/pb"
	"github.com/koliader/tellmi-sdk/token"
)

// The gateway is tested through HTTP against fake users and posts services
// served over real gRPC, so routing, middleware, the SDK clients and the
// gRPC-to-HTTP error mapping are all exercised together.

const testTokenKey = "0123456789abcdef0123456789abcdef"

type fakeUsers struct {
	pb.UnimplementedUsersServer
	blocked bool
}

func (f *fakeUsers) GetMe(context.Context, *pb.Empty) (*pb.UserRes, error) {
	return &pb.UserRes{User: &pb.User{IsBlocked: f.blocked}}, nil
}

type fakePosts struct {
	pb.UnimplementedPostsServer
	deleteAuth []string // the authorization metadata DeletePost received
}

func (f *fakePosts) GetPostByID(_ context.Context, req *pb.GetByIDReq) (*pb.PostRow, error) {
	if req.GetId() != 7 {
		return nil, status.Error(codes.NotFound, "post not found")
	}
	return &pb.PostRow{Id: 7, Title: "hello"}, nil
}

func (f *fakePosts) DeletePost(ctx context.Context, _ *pb.GetByIDReq) (*pb.Success, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	f.deleteAuth = md.Get("authorization")
	return &pb.Success{}, nil
}

func serveGRPC(t *testing.T, register func(*grpc.Server)) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := grpc.NewServer()
	register(srv)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return lis.Addr().String()
}

type testEnv struct {
	server *Server
	users  *fakeUsers
	posts  *fakePosts
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)
	env := &testEnv{users: &fakeUsers{}, posts: &fakePosts{}}
	usersAddr := serveGRPC(t, func(s *grpc.Server) { pb.RegisterUsersServer(s, env.users) })
	postsAddr := serveGRPC(t, func(s *grpc.Server) { pb.RegisterPostsServer(s, env.posts) })

	server, err := NewServer(config.Config{
		UsersServiceAddress: usersAddr,
		PostsServiceAddress: postsAddr,
		TokenKey:            testTokenKey,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = server.usersClient.Close()
		_ = server.postsClient.Close()
	})
	env.server = server
	return env
}

func (e *testEnv) token(t *testing.T, role string) string {
	t.Helper()
	tok, err := e.server.tokenMaker.CreateToken(uuid.New(), role, time.Minute)
	require.NoError(t, err)
	return tok
}

func (e *testEnv) do(method, path, bearer string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	e.server.router.ServeHTTP(rec, req)
	return rec
}

func TestGetPostByID(t *testing.T) {
	env := newTestEnv(t)

	rec := env.do(http.MethodGet, "/posts/7", "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"title":"hello"`)
}

func TestBackendNotFoundIs404(t *testing.T) {
	env := newTestEnv(t)

	rec := env.do(http.MethodGet, "/posts/8", "")
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.Contains(t, rec.Body.String(), "post not found")
}

func TestAuthRouteWithoutTokenIs401(t *testing.T) {
	env := newTestEnv(t)

	rec := env.do(http.MethodDelete, "/posts/7", "")
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Nil(t, env.posts.deleteAuth, "the backend must not be called")
}

func TestAuthRouteForwardsToken(t *testing.T) {
	env := newTestEnv(t)
	tok := env.token(t, "USER")

	rec := env.do(http.MethodDelete, "/posts/7", tok)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, []string{"Bearer " + tok}, env.posts.deleteAuth)
}

func TestBlockedUserIsRejected(t *testing.T) {
	env := newTestEnv(t)
	env.users.blocked = true

	rec := env.do(http.MethodDelete, "/posts/7", env.token(t, "USER"))
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Nil(t, env.posts.deleteAuth, "the backend must not be called")
}

func TestAdminRouteRejectsUser(t *testing.T) {
	env := newTestEnv(t)

	rec := env.do(http.MethodGet, "/users", env.token(t, "USER"))
	require.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAdminRouteAllowsAdmin(t *testing.T) {
	env := newTestEnv(t)

	// ListUsers is not implemented by the fake: reaching it proves the
	// admin check passed, and Unimplemented must not surface as a 2xx.
	rec := env.do(http.MethodGet, "/users", env.token(t, token.RoleAdmin))
	require.NotEqual(t, http.StatusUnauthorized, rec.Code)
	require.GreaterOrEqual(t, rec.Code, 400)
}
