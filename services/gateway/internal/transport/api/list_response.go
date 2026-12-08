package api

import (
	pb "github.com/koliader/tellmi-sdk/proto/pb"
)

/*
 * postsListResponse and commentsListResponse are the JSON shapes for the two
 * paged listings.
 *
 * They exist for the same reason as userResponse: protoc-gen-go tags every
 * scalar `omitempty`, so a totalCount of 0 is dropped from the body. That is
 * worse here than it was for hasAvatar, because zero is a meaningful answer.
 *
 * A member with no posts is exactly who a profile page is opened for most often
 * -- someone who has just registered, or who only ever comments. Their page
 * needs to say "no posts yet". With the field omitted, the client's own type
 * declares totalCount as a required number, so `?? 0` would be needed at every
 * read, and a stricter reading of the type would treat the absence as an error
 * rather than an empty result. The distinction between "no posts" and "the count
 * is unknown" is the whole content of an empty profile.
 *
 * The rows are passed through untouched: they are already plain pb values with no
 * zero-valued fields a client has to distinguish, and rebuilding them here would
 * mean keeping a second copy of the post shape in step with the proto.
 */
type postsListResponse struct {
	Posts []*pb.PostRow `json:"posts"`
	// Total matching the filters, ignoring limit/offset. Always present, and 0 is
	// a real answer rather than an absent field.
	TotalCount int64 `json:"totalCount"`
}

func newPostsListResponse(res *pb.ListPostsRes) postsListResponse {
	if res == nil {
		return postsListResponse{Posts: []*pb.PostRow{}}
	}
	posts := res.GetPosts()
	if posts == nil {
		// Encoded as [] rather than null, so a client can iterate without a
		// guard. "No posts" and "the field is null" should not be two different
		// things for the same answer.
		posts = []*pb.PostRow{}
	}
	return postsListResponse{Posts: posts, TotalCount: res.GetTotalCount()}
}

type commentsListResponse struct {
	Comments   []*pb.CommentRow `json:"comments"`
	TotalCount int64            `json:"totalCount"`
}

func newCommentsListResponse(res *pb.ListCommentsByUserRes) commentsListResponse {
	if res == nil {
		return commentsListResponse{Comments: []*pb.CommentRow{}}
	}
	comments := res.GetComments()
	if comments == nil {
		comments = []*pb.CommentRow{}
	}
	return commentsListResponse{Comments: comments, TotalCount: res.GetTotalCount()}
}
