-- name: CreateUser :one
INSERT INTO users (
  password,
  username,
  email
) VALUES (
  $1, $2, $3
) RETURNING *;

-- name: ListUsers :many
SELECT * FROM users ORDER BY username;

-- name: GetUserByUsername :one
SELECT * FROM users
WHERE username = $1;

-- name: GetUserById :one
SELECT * FROM users
WHERE id = $1;

-- name: GetUserByEmail :one
SELECT * FROM users
WHERE lower(email) = lower($1);

-- name: UpdateUserProfile :one
-- Replaces the whole editable profile in one statement rather than patching
-- field by field.
--
-- The form submits every field at once, so a partial update would mean the
-- service has to work out which fields the client actually touched -- and a
-- client that omits a field because it was unchanged is indistinguishable from
-- one that means to clear it. Treating the payload as the complete desired
-- state removes that ambiguity: `null` here means "no email" or "no bio", which
-- is exactly what clearing the field in the form means.
--
-- `email` and `bio` are nullable columns. Empty strings are normalised to NULL
-- by the service before they get here, so a field the user blanked does not
-- become an empty string that reads as set.
--
-- A conflict on `users_username_key` or on the partial unique index
-- `users_email_key` surfaces as a unique violation, which the service maps to
-- AlreadyExists. The index is on `lower(email)`, so uniqueness is
-- case-insensitive -- `Sam@example.com` and `sam@example.com` are one address.
UPDATE users
SET
  username = $2,
  email    = $3,
  bio      = $4
WHERE id = $1
RETURNING *;

-- name: SetUserAvatar :one
-- `avatar_updated_at` moves on every write so the served image has a stable
-- ETag: same timestamp means same bytes, and the value is available without
-- reading the blob to hash it.
UPDATE users
SET
  avatar            = $2,
  avatar_updated_at = now()
WHERE id = $1
RETURNING *;

-- name: RemoveUserAvatar :one
-- Clears the timestamp too. Leaving it behind would let a later upload collide
-- with an ETag a client already cached, which would serve the removed image.
UPDATE users
SET
  avatar            = NULL,
  avatar_updated_at = NULL
WHERE id = $1
RETURNING *;

-- name: GetUserAvatar :one
-- Deliberately selects the two avatar columns rather than the whole row. This is
-- on the serving path for every page view that shows an avatar, and `SELECT *`
-- here would drag the password hash along with it.
--
-- A user with no avatar returns one row with NULLs; a user who does not exist
-- returns no rows, which is what separates "no avatar" from "no such user".
SELECT
  avatar,
  avatar_updated_at
FROM users
WHERE id = $1;

-- name: SetUserBlocked :one
UPDATE users
SET is_blocked = $2
WHERE id = $1
RETURNING *;

-- name: IsUserBlocked :one
-- Used by the gateway to reject requests from blocked accounts without a full
-- user lookup.
SELECT is_blocked FROM users WHERE id = $1;
