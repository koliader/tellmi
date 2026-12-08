package domain

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/koliader/tellmi-sdk/proto/pb"
)

// The cache holds PostRow as JSON; entries written when it held pb.PostRow
// must read back the same, and new entries must look the same.
func TestPostRowJSONMatchesProto(t *testing.T) {
	old := &pb.PostRow{
		Id: 7, Title: "t", Description: "d",
		User:      &pb.User{Id: "u", Username: "alice", HasAvatar: true, AvatarUpdatedAt: 42},
		Category:  &pb.Category{Id: 3, Name: "c", Color: "#123456"},
		CreatedAt: 1700000000000, CommentsCount: 5,
	}
	row := &PostRow{
		ID: 7, Title: "t", Description: "d",
		User:      &Author{ID: "u", Username: "alice", HasAvatar: true, AvatarUpdatedAt: 42},
		Category:  &PostCategory{ID: 3, Name: "c", Color: "#123456"},
		CreatedAt: 1700000000000, CommentsCount: 5,
	}
	want, err := json.Marshal(old)
	require.NoError(t, err)
	got, err := json.Marshal(row)
	require.NoError(t, err)
	require.Equal(t, string(want), string(got))

	var decoded PostRow
	require.NoError(t, json.Unmarshal(want, &decoded))
	require.Equal(t, *row, decoded)

	empty, err := json.Marshal(&PostRow{User: &Author{}, Category: &PostCategory{}})
	require.NoError(t, err)
	wantEmpty, err := json.Marshal(&pb.PostRow{User: &pb.User{}, Category: &pb.Category{}})
	require.NoError(t, err)
	require.Equal(t, string(wantEmpty), string(empty))
}
