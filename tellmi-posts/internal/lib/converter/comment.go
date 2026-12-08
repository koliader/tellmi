package converter

import (
	"sync"

	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
)

func ConvertComment(comment db.Comment) *pb.Comment {
	return &pb.Comment{
		Id:        comment.ID,
		Comment:   comment.Comment,
		PostId:    comment.PostID,
		UserId:    comment.UserID.String(),
		CreatedAt: comment.CreatedAt.UnixMilli(),
	}
}

var commentsPool = sync.Pool{
	New: func() interface{} {
		return &db.Comment{}
	},
}

func ConvertComments(comments []db.Comment) []*pb.Comment {
	converted := make([]*pb.Comment, 0, len(comments))
	for _, comment := range comments {
		c := commentsPool.Get().(*db.Comment)
		*c = comment
		converted = append(converted, ConvertComment(*c))
		commentsPool.Put(c)
	}
	return converted
}

func ConvertCommentRow(row db.ListCommentsByPostRow) *pb.CommentRow {
	user := pb.User{Id: row.UserID.String(), Username: row.CommenterUsername}
	// Avatar state only, never the bytes; see ConvertListPostRow for why the flag
	// follows the timestamp rather than being taken on its own.
	if row.CommenterAvatarUpdatedAt.Valid {
		user.HasAvatar = true
		user.AvatarUpdatedAt = row.CommenterAvatarUpdatedAt.Time.UnixMilli()
	}
	category := pb.Category{
		Id:    row.CategoryID,
		Name:  row.CategoryName,
		Color: row.CategoryColor,
	}
	postAuthor := pb.User{Id: row.PostAuthorID.String(), Username: row.PostAuthorUsername}
	post := pb.PostRow{
		Id:          row.PostID,
		Title:       row.Title,
		Description: row.Description,
		User:        &postAuthor,
		Category:    &category,
		CreatedAt:   row.PostCreatedAt.UnixMilli(),
	}
	return &pb.CommentRow{
		Id:        row.ID,
		Comment:   row.Comment,
		PostId:    row.PostID,
		User:      &user,
		Post:      &post,
		CreatedAt: row.CreatedAt.UnixMilli(),
		// Zero when never edited, so the client can show the marker from this one
		// value rather than trusting a flag that could disagree with it.
		UpdatedAt: editedAt(row.UpdatedAt),
	}
}

// ConvertCommentByUserRow mirrors ConvertCommentRow for the profile page's
// comments tab.
//
// The two row types are generated separately by sqlc, so they cannot share one
// function even though every field is the same and in the same order. Building
// the pb value field by field rather than converting the by-post row keeps the
// two from drifting: a new column added to the query has to be handled here too,
// and the compiler says so.
func ConvertCommentByUserRow(row db.ListCommentsByUserRow) *pb.CommentRow {
	user := pb.User{Id: row.UserID.String(), Username: row.CommenterUsername}
	// Avatar state only, never the bytes; see ConvertListPostRow for why the flag
	// follows the timestamp rather than being taken on its own.
	if row.CommenterAvatarUpdatedAt.Valid {
		user.HasAvatar = true
		user.AvatarUpdatedAt = row.CommenterAvatarUpdatedAt.Time.UnixMilli()
	}
	category := pb.Category{
		Id:    row.CategoryID,
		Name:  row.CategoryName,
		Color: row.CategoryColor,
	}
	postAuthor := pb.User{Id: row.PostAuthorID.String(), Username: row.PostAuthorUsername}
	post := pb.PostRow{
		Id:          row.PostID,
		Title:       row.Title,
		Description: row.Description,
		User:        &postAuthor,
		Category:    &category,
		CreatedAt:   row.PostCreatedAt.UnixMilli(),
	}
	return &pb.CommentRow{
		Id:        row.ID,
		Comment:   row.Comment,
		PostId:    row.PostID,
		User:      &user,
		Post:      &post,
		CreatedAt: row.CreatedAt.UnixMilli(),
		// Zero when never edited, so the client can show the marker from this one
		// value rather than trusting a flag that could disagree with it.
		UpdatedAt: editedAt(row.UpdatedAt),
	}
}

func ConvertCommentRowsByUser(rows []db.ListCommentsByUserRow) []*pb.CommentRow {
	converted := make([]*pb.CommentRow, 0, len(rows))
	for _, row := range rows {
		converted = append(converted, ConvertCommentByUserRow(row))
	}
	return converted
}

var commentRowPool = sync.Pool{
	New: func() any {
		return &db.ListCommentsByPostRow{}
	},
}

func ConvertCommentRows(rows []db.ListCommentsByPostRow) []*pb.CommentRow {
	converted := make([]*pb.CommentRow, 0, len(rows))
	for _, row := range rows {
		r := commentRowPool.Get().(*db.ListCommentsByPostRow)
		*r = row
		converted = append(converted, ConvertCommentRow(*r))
		commentRowPool.Put(r)
	}
	return converted
}

// editedAt converts the optional edit time, normalising "never edited" to zero.
//
// A valid zero time is treated as never edited: a comment cannot have been edited
// at the epoch, and passing the zero time through would render a marker and a
// relative time of 56 years.
func editedAt(t pgtype.Timestamptz) int64 {
	if !t.Valid || t.Time.IsZero() {
		return 0
	}
	return t.Time.UnixMilli()
}
