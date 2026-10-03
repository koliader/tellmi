package converter

import (
	"sync"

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

// TODO rename the functions
func ConvertListPostRow(post db.ListPostsRow) *pb.PostRow {
	category := pb.Category{Id: post.CategoryID, Name: post.CategoryName, Color: post.CategoryColor}
	/*
	 * Avatar state, not the bytes. The client uses it to decide between the
	 * picture and an initial, and to name a cache-busting version of the URL it
	 * then fetches from /avatars/:id.
	 *
	 * HasAvatar and the timestamp are read together and the flag is only set when
	 * there is a timestamp to go with it. Taking the flag on its own would let a
	 * row whose event has not arrived advertise a picture at version 0, which is
	 * a URL no cache entry can ever match.
	 */
	user := pb.User{Id: post.UserID.String(), Username: post.Username}
	if post.UserAvatarUpdatedAt.Valid {
		user.HasAvatar = true
		user.AvatarUpdatedAt = post.UserAvatarUpdatedAt.Time.UnixMilli()
	}
	return &pb.PostRow{
		Id:            post.ID,
		Title:         post.Title,
		Description:   post.Description,
		User:          &user,
		Category:      &category,
		CreatedAt:     post.CreatedAt.UnixMilli(),
		CommentsCount: post.CommentsCount,
	}
}

var postsRowPool = sync.Pool{
	New: func() any {
		return &db.ListPostsRow{}
	},
}

func ConvertPostRows(rows []db.ListPostsRow) []*pb.PostRow {
	converted := make([]*pb.PostRow, 0, len(rows))
	for _, row := range rows {
		r := postsRowPool.Get().(*db.ListPostsRow)
		*r = row
		converted = append(converted, ConvertListPostRow(*r))
		postsRowPool.Put(r)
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

func ConvertGetPostByIDRow(post db.GetPostByIDRow) *pb.PostRow {
	category := pb.Category{
		Id:    post.CategoryID,
		Name:  post.CategoryName,
		Color: post.CategoryColor,
	}

	user := pb.User{
		Id:       post.UserID.String(),
		Username: post.Username,
	}
	// Avatar state, not the bytes; see ConvertListPostRow for why the flag
	// follows the timestamp rather than being taken on its own.
	if post.UserAvatarUpdatedAt.Valid {
		user.HasAvatar = true
		user.AvatarUpdatedAt = post.UserAvatarUpdatedAt.Time.UnixMilli()
	}

	return &pb.PostRow{
		Id:            post.ID,
		Title:         post.Title,
		Description:   post.Description,
		User:          &user,
		Category:      &category,
		CreatedAt:     post.CreatedAt.UnixMilli(),
		CommentsCount: post.CommentsCount,
	}
}
