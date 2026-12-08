-- name: CreateUser :one
INSERT INTO users (
  id,
  username 
) VALUES (
  $1, $2
) ON CONFLICT (id) DO NOTHING
RETURNING *;

-- name: ListUsers :many
SELECT * FROM users;

-- name: GetUser :one
SELECT * FROM users
WHERE id = $1;

-- name: GetUserByUsername :one
SELECT * FROM users
WHERE username = $1;

-- name: UpdateUser :one
-- The single write path for every change to a mirrored member, so the two fields
-- cannot be updated out of step with each other.
--
-- `has_avatar` and `avatar_updated_at` are written together and always agree:
-- a null timestamp means no avatar, so a row can never claim a picture whose
-- version the client cannot name.
UPDATE users
SET
  username           = sqlc.arg(new_username),
  has_avatar         = sqlc.arg(has_avatar),
  avatar_updated_at  = sqlc.arg(avatar_updated_at)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: ListPostIdsByUser :many
-- Every post whose cached row carries this user's denormalised name.
--
-- Needed because a cached PostRow embeds the author's username, so a rename
-- leaves every cached copy of that member's posts showing the old name. Those
-- entries have no TTL, so without this the wrong name is permanent, not stale.
SELECT id
FROM posts
WHERE user_id = sqlc.arg(id)
ORDER BY id;
