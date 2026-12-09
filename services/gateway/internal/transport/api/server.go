package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"

	"github.com/koliader/tellmi-gateway/internal/config"
	"github.com/koliader/tellmi-gateway/internal/transport/api/middleware"
	"github.com/koliader/tellmi-gateway/internal/transport/api/validator"
	posts_client "github.com/koliader/tellmi-sdk/clients/posts"
	users_client "github.com/koliader/tellmi-sdk/clients/users"
	"github.com/koliader/tellmi-sdk/token"
)

// timeout bounds a whole request, backend calls included.
var timeout = time.Second * 60

// blockedCheckTimeout bounds the blocked-state lookup that runs on every
// authenticated request, so a slow users service cannot stall the gateway.
var blockedCheckTimeout = time.Second * 2

type Server struct {
	router      *gin.Engine
	config      config.Config
	usersClient *users_client.Client
	postsClient *posts_client.Client
	tokenMaker  token.Maker
	middleware  *middleware.Middleware
}

func NewServer(config config.Config) (*Server, error) {
	if err := validator.RegisterCustomValidators(); err != nil {
		return nil, fmt.Errorf("error to register custom validators: %v", err)
	}

	usersClient := users_client.NewClient(config.UsersServiceAddress)
	postsClient := posts_client.NewClient(config.PostsServiceAddress)

	tokenMaker, err := token.NewJWTMaker(config.TokenKey)
	if err != nil {
		return nil, fmt.Errorf("error to create token maker: %v", err)
	}

	server := Server{
		config:      config,
		usersClient: usersClient,
		postsClient: postsClient,
		tokenMaker:  tokenMaker,
	}
	server.setupRouter()
	return &server, nil
}

func (s *Server) setupRouter() {
	router := gin.Default()
	router.ContextWithFallback = true

	c := cors.New(cors.Config{
		AllowMethods: []string{
			http.MethodGet,
			http.MethodPost,
			http.MethodPut,
			http.MethodDelete,
			http.MethodPatch,
		},
		AllowAllOrigins:  true,
		AllowCredentials: true,
		AllowHeaders:     []string{"Content-Type", "Authorization", "Refresh-Token"},
	})

	// Every middleware that applies to all routes is attached here; the auth
	// and admin checks are attached per group below.
	router.Use(c, otelgin.Middleware("tellmi-gateway"), requestLogger(), requestTimeout(timeout))

	m := middleware.NewMiddleware(s.tokenMaker, newBlockedResolver(s.usersClient))
	s.middleware = m
	authRoutes := router.Group("/").Use(m.AuthMiddleware())
	adminRoutes := router.Group("/").Use(m.AdminMiddleware())

	// auth
	router.POST("/auth/register", s.register)
	router.POST("/auth/login", s.login)
	router.POST("/auth/refresh", s.refresh)

	// users
	router.GET("/users/:id", s.getUserByID)
	router.GET("/profiles/:id", s.getPublicProfile)
	authRoutes.GET("/me", s.GetMe)
	adminRoutes.GET("/users", s.listUsers)
	adminRoutes.PATCH("/users/:id/:action", s.setUserBlocked)
	authRoutes.PUT("/users", s.updateUser)
	authRoutes.PUT("/users/avatar", s.setUserAvatar)
	authRoutes.DELETE("/users/avatar", s.removeUserAvatar)
	router.GET("/avatars/:id", s.getUserAvatar)

	// posts
	authRoutes.POST("/posts", s.createPost)
	router.GET("/posts", s.listPosts)
	router.GET("/posts/:id", s.getPostByID)
	authRoutes.PUT("/posts", s.editPost)
	authRoutes.DELETE("/posts/:id", s.deletePost)
	authRoutes.POST("/posts/:id/restore", s.restorePost)

	// categories
	adminRoutes.POST("/categories", s.createCategory)
	router.GET("/categories", s.listCategories)
	adminRoutes.PUT("/categories", s.editCategory)
	adminRoutes.DELETE("/categories/:id", s.deleteCategory)

	// comments
	authRoutes.POST("/comments", s.createComment)
	router.GET("/comments/post/:id", s.listCommentsByPost)
	// By author, for a profile's comments tab. Outside authRoutes because a
	// profile is readable while signed out.
	router.GET("/comments/user/:userId", s.listCommentsByUser)
	authRoutes.PUT("/comments", s.editComment)
	authRoutes.DELETE("/comments/:id", s.deleteComment)

	s.router = router
}

// shutdownTimeout is how long in-flight requests get to finish once the
// process is asked to stop. It is longer than nothing and shorter than the
// grace period an orchestrator gives before killing the process.
const shutdownTimeout = 20 * time.Second

// Serve answers HTTP on address until ctx is cancelled, then stops accepting
// connections and waits for in-flight requests to finish. The gRPC client
// connections are closed once nothing can use them.
func (s *Server) Serve(ctx context.Context, address string) error {
	defer closeClient("users", s.usersClient.Close)
	defer closeClient("posts", s.postsClient.Close)

	srv := &http.Server{Addr: address, Handler: s.router}

	errs := make(chan error, 1)
	go func() { errs <- srv.ListenAndServe() }()

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	return nil
}

func closeClient(name string, closeFn func() error) {
	if err := closeFn(); err != nil {
		log.Warn().Err(err).Str("client", name).Msg("closing gRPC client")
	}
}
