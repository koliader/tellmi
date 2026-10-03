package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"

	"github.com/koliader/tellmi-gateway/internal/config"
	"github.com/koliader/tellmi-gateway/internal/lib/middleware"
	"github.com/koliader/tellmi-gateway/internal/lib/validator"
	posts_client "github.com/koliader/tellmi-sdk/clients/posts"
	users_client "github.com/koliader/tellmi-sdk/clients/users"
	"github.com/koliader/tellmi-sdk/token"
)

var timeout = time.Second * 60

// blockedCheckTimeout bounds the blocked-state lookup that runs on every
// authenticated request, so a slow users service cannot stall the gateway.
var blockedCheckTimeout = time.Second * 2

type Server struct {
	router      *gin.Engine
	config      config.Config
	usersClient users_client.Client
	postsClient posts_client.Client
	// usersClientRef is the same client as usersClient, kept as a pointer for
	// the components that need to construct a client (the blocked resolver).
	usersClientRef *users_client.Client
	tokenMaker     token.Maker
	middleware     *middleware.Middleware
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
		config:         config,
		usersClient:    *usersClient,
		postsClient:    *postsClient,
		usersClientRef: usersClient,
		tokenMaker:     tokenMaker,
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

	router.Use(c, otelgin.Middleware("tellmi-gateway"), requestLogger())

	m := middleware.NewMiddleware(s.tokenMaker, newBlockedResolver(s.usersClientRef))
	s.middleware = m
	authRoutes := router.Group("/").Use(m.AuthMiddleware())
	adminRoutes := router.Group("/").Use(m.AdminMiddleware())

	// auth
	router.POST("/auth/register", s.register)
	router.POST("/auth/login", s.login)
	router.POST("/auth/refresh", s.refresh)

	// users
	router.GET("/users/:id", s.getUserById)
	// Public profile lookup. A separate path rather than a query flag on
	// /users/:id, because that route is admin-only and gin's router would match
	// it first -- the flag would have to be checked before the auth middleware
	// could tell the two apart.
	router.GET("/profiles/:id", s.getPublicProfile)
	authRoutes.GET("/me", s.GetMe)
	adminRoutes.GET("/users", s.listUsers)
	adminRoutes.PATCH("/users/:id/:action", s.setUserBlocked)
	authRoutes.PUT("/users", s.updateUser)
	// Avatar upload takes a raw image body, so it is not a JSON endpoint and the
	// Content-Type is whatever the client actually sends.
	authRoutes.PUT("/users/avatar", s.setUserAvatar)
	authRoutes.DELETE("/users/avatar", s.removeUserAvatar)
	// Serving is deliberately outside the auth group: avatars sit beside other
	// members' posts, so an anonymous reader has to be able to fetch one.
	router.GET("/avatars/:id", s.getUserAvatar)

	// posts
	authRoutes.POST("/posts", s.createPost)
	router.GET("/posts", s.listPosts)
	router.GET("/posts/:id", s.getPostById)
	authRoutes.PUT("/posts", s.editPost)
	authRoutes.DELETE("/posts/:id", s.deletePost)
	// The other end of delete, for undo. Same auth group and the same permission
	// check as the delete it reverses.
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

func (s *Server) Start(address string) error {
	return s.router.Run(address)
}
