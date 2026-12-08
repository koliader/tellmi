package posts_server

import (
	"context"

	"github.com/koliader/tellmi-posts/internal/domain"
	categories_service "github.com/koliader/tellmi-posts/internal/service/categories"
	comments_service "github.com/koliader/tellmi-posts/internal/service/comments"
	posts_service "github.com/koliader/tellmi-posts/internal/service/posts"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	grpcmiddleware "github.com/koliader/tellmi-sdk/middleware"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
	"github.com/koliader/tellmi-sdk/token"
)

// The services the handlers call into. They know nothing of protobuf:
// requests and responses are converted here.

type PostsService interface {
	ListPosts(ctx context.Context, req posts_service.ListPostsParams) (*domain.PostPage, error)
	CreatePost(ctx context.Context, req posts_service.CreatePostParams, payload *token.Payload) (*db.Post, error)
	GetPostByID(ctx context.Context, id int64) (*domain.PostRow, error)
	EditPost(ctx context.Context, req posts_service.EditPostParams, payload *token.Payload) (*db.Post, error)
	DeletePost(ctx context.Context, id int64, payload *token.Payload) error
	RestorePost(ctx context.Context, id int64, payload *token.Payload) error
}

type CategoriesService interface {
	CreateCategory(ctx context.Context, name, color string) (*db.Category, error)
	ListCategories(ctx context.Context) (*[]db.Category, error)
	EditCategory(ctx context.Context, req categories_service.EditCategoryParams) error
	DeleteCategory(ctx context.Context, id int64) error
}

type CommentsService interface {
	CreateComment(ctx context.Context, postID int64, text string, payload *token.Payload) (*db.Comment, error)
	ListCommentsByUser(ctx context.Context, req comments_service.ListCommentsByUserParams) (*[]db.ListCommentsByUserRow, int64, error)
	ListCommentsByPost(ctx context.Context, postID int64) (*[]db.ListCommentsByPostRow, error)
	EditComment(ctx context.Context, id int64, text string, payload *token.Payload) (*db.Comment, error)
	DeleteComment(ctx context.Context, id int64, payload *token.Payload) error
}

type Server struct {
	pb.UnimplementedPostsServer
	posts_service      PostsService
	categories_service CategoriesService
	comments_service   CommentsService
	middleware         *grpcmiddleware.GrpcMiddleware
}

func NewServer(
	postsService PostsService,
	categoriesService CategoriesService,
	commentsService CommentsService,
	mw *grpcmiddleware.GrpcMiddleware,
) *Server {
	return &Server{
		posts_service:      postsService,
		categories_service: categoriesService,
		comments_service:   commentsService,
		middleware:         mw,
	}
}
