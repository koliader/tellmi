package model

type IDReq struct {
	ID string `uri:"id" binding:"required"`
}

type SetUserBlockedReq struct {
	ID        string `uri:"id" binding:"required"`
	IsBlocked bool   `form:"isBlocked" json:"isBlocked"`
}

type AuthHeaders struct {
	Token string
}

type PaginationReq struct {
	Limit  int64 `uri:"limit" form:"limit"`
	Offset int64 `uri:"offset" form:"offset"`
}

// ListPostsReq is the query for the posts feed. Search and CategoryID are
// optional filters (zero/empty means "no filter") and Sort is either
// "newest" or "oldest".
type ListPostsReq struct {
	Limit      int64  `uri:"limit" form:"limit"`
	Offset     int64  `uri:"offset" form:"offset"`
	Search     string `uri:"search" form:"search"`
	CategoryID int64  `uri:"categoryId" form:"categoryId"`
	Sort       string `uri:"sort" form:"sort"`
	// One author's posts, for a profile page. Empty means every author.
	//
	// A uuid string rather than the numeric id used for categories, because that
	// is what a user is keyed by: the profile page already holds it and would
	// otherwise have to translate it into something the API translates back.
	UserID string `uri:"userId" form:"userId"`
}

// ListCommentsByUserReq pages through one member's comments, for the comments
// tab on a profile.
type ListCommentsByUserReq struct {
	UserID string `uri:"userId" form:"userId"`
	Limit  int64  `uri:"limit" form:"limit"`
	Offset int64  `uri:"offset" form:"offset"`
}
