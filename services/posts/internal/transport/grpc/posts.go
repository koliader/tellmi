package posts_server

import (
	"context"
	categories_service "github.com/koliader/tellmi-posts/internal/service/categories"
	comments_service "github.com/koliader/tellmi-posts/internal/service/comments"
	posts_service "github.com/koliader/tellmi-posts/internal/service/posts"

	"github.com/koliader/tellmi-posts/internal/transport/grpc/converter"
	apperr "github.com/koliader/tellmi-sdk/errors"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
)

// Posts

func (s *Server) CreatePost(ctx context.Context, req *pb.CreatePostReq) (*pb.Post, error) {
	payload, err := s.middleware.AuthorizeUser(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize user: %v", err)
	}
	post, err := s.postsService.CreatePost(ctx, posts_service.CreatePostParams{
		Title:       req.GetTitle(),
		Description: req.GetDescription(),
		CategoryID:  req.GetCategoryId(),
	}, payload)
	if err != nil {
		return nil, err
	}
	convertedPost := converter.ConvertPost(*post)
	return convertedPost, nil
}

func (s *Server) ListPosts(ctx context.Context, req *pb.ListPostsReq) (*pb.ListPostsRes, error) {
	page, err := s.postsService.ListPosts(ctx, posts_service.ListPostsParams{
		Limit:      req.GetLimit(),
		Offset:     req.GetOffset(),
		Search:     req.GetSearch(),
		CategoryID: req.GetCategoryId(),
		Sort:       req.GetSort(),
		UserID:     req.GetUserId(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.ListPostsRes{Posts: converter.ConvertPostRows(page.Posts), TotalCount: page.TotalCount}, nil
}

func (s *Server) GetPostByID(ctx context.Context, req *pb.GetByIDReq) (*pb.PostRow, error) {
	post, err := s.postsService.GetPostByID(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return converter.ConvertPostRow(post), nil
}

func (s *Server) EditPost(ctx context.Context, req *pb.EditPostReq) (*pb.Post, error) {
	payload, err := s.middleware.AuthorizeUser(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize user: %v", err)
	}

	post, err := s.postsService.EditPost(ctx, posts_service.EditPostParams{
		ID:          req.GetId(),
		Title:       req.GetTitle(),
		Description: req.GetDescription(),
		CategoryID:  req.GetCategoryId(),
	}, payload)
	if err != nil {
		return nil, err
	}
	return converter.ConvertPost(*post), nil
}

func (s *Server) DeletePost(ctx context.Context, req *pb.GetByIDReq) (*pb.Success, error) {
	payload, err := s.middleware.AuthorizeUser(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize user: %v", err)
	}

	err = s.postsService.DeletePost(ctx, req.GetId(), payload)
	if err != nil {
		return nil, err
	}
	return &pb.Success{Message: "post deleted"}, nil
}

func (s *Server) RestorePost(ctx context.Context, req *pb.GetByIDReq) (*pb.Success, error) {
	payload, err := s.middleware.AuthorizeUser(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize user: %v", err)
	}

	if err := s.postsService.RestorePost(ctx, req.GetId(), payload); err != nil {
		return nil, err
	}
	return &pb.Success{}, nil
}

// Categories

func (s *Server) CreateCategory(ctx context.Context, req *pb.CreateCategoryReq) (*pb.Category, error) {
	_, err := s.middleware.AuthorizeAdmin(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize admin: %v", err)

	}
	category, err := s.categoriesService.CreateCategory(ctx, req.GetName(), req.GetColor())
	if err != nil {
		return nil, err
	}
	return converter.ConvertCategory(*category), nil
}

func (s *Server) ListCategories(ctx context.Context, _ *pb.Empty) (*pb.ListCategoriesRes, error) {
	categories, err := s.categoriesService.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	return &pb.ListCategoriesRes{Categories: converter.ConvertCategories(*categories)}, nil
}

// TODO access only for ADMIN
func (s *Server) EditCategory(ctx context.Context, req *pb.EditCategoryReq) (*pb.Success, error) {
	_, err := s.middleware.AuthorizeAdmin(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize admin: %v", err)
	}

	err = s.categoriesService.EditCategory(ctx, categories_service.EditCategoryParams{
		ID:    req.GetId(),
		Name:  req.GetName(),
		Color: req.GetColor(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.Success{Message: "category updated"}, nil
}

func (s *Server) DeleteCategory(ctx context.Context, req *pb.GetByIDReq) (*pb.Success, error) {
	_, err := s.middleware.AuthorizeAdmin(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize admin: %v", err)
	}

	err = s.categoriesService.DeleteCategory(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &pb.Success{Message: "category deleted"}, nil
}

// Comments

func (s *Server) CreateComment(ctx context.Context, req *pb.CreateCommentReq) (*pb.Comment, error) {
	payload, err := s.middleware.AuthorizeUser(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize user: %v", err)
	}

	comment, err := s.commentsService.CreateComment(ctx, req.GetPostId(), req.GetComment(), payload)
	if err != nil {
		return nil, err
	}
	return converter.ConvertComment(*comment), nil
}

func (s *Server) ListCommentsByUser(ctx context.Context, req *pb.ListCommentsByUserReq) (*pb.ListCommentsByUserRes, error) {
	rows, total, err := s.commentsService.ListCommentsByUser(ctx, comments_service.ListCommentsByUserParams{
		UserID: req.GetUserId(),
		Limit:  req.GetLimit(),
		Offset: req.GetOffset(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.ListCommentsByUserRes{
		Comments:   converter.ConvertCommentRowsByUser(*rows),
		TotalCount: total,
	}, nil
}

func (s *Server) ListCommentsByPost(ctx context.Context, req *pb.GetByIDReq) (*pb.ListCommentsRes, error) {
	comments, err := s.commentsService.ListCommentsByPost(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	convertedComments := converter.ConvertCommentRows(*comments)
	return &pb.ListCommentsRes{Comments: convertedComments}, nil
}

func (s *Server) EditComment(ctx context.Context, req *pb.EditCommentReq) (*pb.Comment, error) {
	payload, err := s.middleware.AuthorizeUser(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize user: %v", err)
	}

	comment, err := s.commentsService.EditComment(ctx, req.GetId(), req.GetComment(), payload)
	if err != nil {
		return nil, err
	}
	return converter.ConvertComment(*comment), nil
}

func (s *Server) DeleteComment(ctx context.Context, req *pb.GetByIDReq) (*pb.Success, error) {
	payload, err := s.middleware.AuthorizeUser(ctx)
	if err != nil {
		return nil, apperr.New(apperr.Unauthenticated, "error to authorize user: %v", err)
	}

	err = s.commentsService.DeleteComment(ctx, req.GetId(), payload)
	if err != nil {
		return nil, err
	}
	return &pb.Success{Message: "comment deleted"}, nil
}
