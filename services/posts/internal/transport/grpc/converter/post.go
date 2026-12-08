package converter

import (
	"sync"

	"github.com/koliader/tellmi-posts/internal/domain"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
)

func ConvertPost(post db.Post) *pb.Post {
	return &pb.Post{
		Id:          post.ID,
		Title:       post.Title,
		Description: post.Description,
		UserId:      post.UserID.String(),
		CategoryId:  post.CategoryID,
	}
}

// ConvertPostRow turns the read model into its wire form.
func ConvertPostRow(post *domain.PostRow) *pb.PostRow {
	row := &pb.PostRow{
		Id:            post.ID,
		Title:         post.Title,
		Description:   post.Description,
		CreatedAt:     post.CreatedAt,
		CommentsCount: post.CommentsCount,
	}
	if post.User != nil {
		row.User = &pb.User{
			Id:              post.User.ID,
			Username:        post.User.Username,
			HasAvatar:       post.User.HasAvatar,
			AvatarUpdatedAt: post.User.AvatarUpdatedAt,
		}
	}
	if post.Category != nil {
		row.Category = &pb.Category{Id: post.Category.ID, Name: post.Category.Name, Color: post.Category.Color}
	}
	return row
}

func ConvertPostRows(posts []*domain.PostRow) []*pb.PostRow {
	converted := make([]*pb.PostRow, 0, len(posts))
	for _, post := range posts {
		converted = append(converted, ConvertPostRow(post))
	}
	return converted
}

var postsPool = sync.Pool{
	New: func() any {
		return &db.Post{}
	},
}

func ConvertPosts(posts []db.Post) []*pb.Post {
	converted := make([]*pb.Post, 0, len(posts))
	for _, post := range posts {
		p := postsPool.Get().(*db.Post)
		*p = post
		converted = append(converted, ConvertPost(*p))
		postsPool.Put(p)
	}
	return converted
}
