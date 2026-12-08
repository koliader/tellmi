// Package domain holds the read models the posts service builds and caches.
//
// The JSON tags match the protobuf messages these used to be, field for field
// and in the same order, so entries already in Redis decode unchanged and new
// ones are byte-identical to what was cached before.
package domain

// Author is a post's writer as the posts service knows them.
type Author struct {
	ID       string `json:"id,omitempty"`
	Username string `json:"username,omitempty"`
	// Avatar state, not the bytes: the client picks a picture or an initial and
	// names a cache-busting version of /avatars/:id. Epoch milliseconds.
	HasAvatar       bool  `json:"hasAvatar,omitempty"`
	AvatarUpdatedAt int64 `json:"avatarUpdatedAt,omitempty"`
}

// PostCategory is the category as shown on a post.
type PostCategory struct {
	ID    int64  `json:"id,omitempty"`
	Name  string `json:"name,omitempty"`
	Color string `json:"color,omitempty"`
}

// PostRow is a post with its author, category and comment count.
type PostRow struct {
	ID          int64         `json:"id,omitempty"`
	Title       string        `json:"title,omitempty"`
	Description string        `json:"description,omitempty"`
	User        *Author       `json:"user,omitempty"`
	Category    *PostCategory `json:"category,omitempty"`
	// Epoch milliseconds.
	CreatedAt     int64 `json:"createdAt,omitempty"`
	CommentsCount int64 `json:"commentsCount,omitempty"`
}

// PostPage is one page of the feed and the number of posts matching the
// filters regardless of paging.
type PostPage struct {
	Posts      []*PostRow
	TotalCount int64
}
