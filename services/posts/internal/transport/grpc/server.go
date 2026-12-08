package posts_server

import (
	categories_service "github.com/koliader/tellmi-posts/internal/service/categories"
	comments_service "github.com/koliader/tellmi-posts/internal/service/comments"
	posts_service "github.com/koliader/tellmi-posts/internal/service/posts"
	grpcmiddleware "github.com/koliader/tellmi-sdk/middleware"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
)

type Server struct {
	pb.UnimplementedPostsServer
	posts_service      *posts_service.Service
	categories_service *categories_service.Service
	comments_service   *comments_service.Service
	middleware         *grpcmiddleware.GrpcMiddleware
}

func NewServer(
	postsService *posts_service.Service,
	categoriesService *categories_service.Service,
	commentsService *comments_service.Service,
	mw *grpcmiddleware.GrpcMiddleware,
) *Server {
	return &Server{
		posts_service:      postsService,
		categories_service: categoriesService,
		comments_service:   commentsService,
		middleware:         mw,
	}
}
