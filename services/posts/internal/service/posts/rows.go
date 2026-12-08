package posts_service

import (
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/koliader/tellmi-posts/internal/domain"
	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
)

/*
 * author builds a post's author with avatar state, not the bytes. The client
 * uses it to decide between the picture and an initial, and to name a
 * cache-busting version of the URL it then fetches from /avatars/:id.
 *
 * HasAvatar and the timestamp are read together and the flag is only set when
 * there is a timestamp to go with it. Taking the flag on its own would let a
 * row whose event has not arrived advertise a picture at version 0, which is
 * a URL no cache entry can ever match.
 */
func author(id, username string, avatarUpdatedAt pgtype.Timestamptz) *domain.Author {
	user := &domain.Author{ID: id, Username: username}
	if avatarUpdatedAt.Valid {
		user.HasAvatar = true
		user.AvatarUpdatedAt = avatarUpdatedAt.Time.UnixMilli()
	}
	return user
}

func postRowFromList(post db.ListPostsRow) *domain.PostRow {
	return &domain.PostRow{
		ID:            post.ID,
		Title:         post.Title,
		Description:   post.Description,
		User:          author(post.UserID.String(), post.Username, post.UserAvatarUpdatedAt),
		Category:      &domain.PostCategory{ID: post.CategoryID, Name: post.CategoryName, Color: post.CategoryColor},
		CreatedAt:     post.CreatedAt.UnixMilli(),
		CommentsCount: post.CommentsCount,
	}
}

func postRowsFromList(rows []db.ListPostsRow) []*domain.PostRow {
	converted := make([]*domain.PostRow, 0, len(rows))
	for _, row := range rows {
		converted = append(converted, postRowFromList(row))
	}
	return converted
}

func postRowFromGet(post db.GetPostByIDRow) *domain.PostRow {
	return &domain.PostRow{
		ID:            post.ID,
		Title:         post.Title,
		Description:   post.Description,
		User:          author(post.UserID.String(), post.Username, post.UserAvatarUpdatedAt),
		Category:      &domain.PostCategory{ID: post.CategoryID, Name: post.CategoryName, Color: post.CategoryColor},
		CreatedAt:     post.CreatedAt.UnixMilli(),
		CommentsCount: post.CommentsCount,
	}
}
