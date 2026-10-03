-- name: CreateCategory :one
INSERT INTO categories (
  name,
  color
) VALUES (
  $1, $2
) RETURNING *;

-- name: ListCategories :many
SELECT * FROM categories;

-- name: GetCategoryById :one
SELECT * FROM categories
WHERE id = $1;

-- name: EditCategory :exec
UPDATE categories
SET name = $2,
    color = $3
WHERE id = $1;

-- name: DeleteCategory :exec
DELETE FROM categories
WHERE id = $1;

-- name: EnsureFallbackCategory :one
-- The fallback is addressed by name, never by a hardcoded id, so the id stays
-- owned by the identity column. Created on demand rather than assumed to exist:
-- an admin is free to delete it like any other category, and the next deletion
-- that needs somewhere to put its posts simply makes it again. The `DO UPDATE`
-- is a deliberate no-op (it rewrites the name with the value it already has) so
-- that RETURNING yields the existing row instead of returning nothing on
-- conflict.
INSERT INTO categories (name, color)
VALUES ($1, $2)
ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
RETURNING id;

-- name: ReassignPostsCategory :many
-- Must run inside the same transaction as the delete it precedes. `posts` has no
-- foreign key to `categories` (dropped in migration 000002 so that the
-- RabbitMQ-fed projections can arrive out of order), which is exactly why
-- deleting a category used to leave its posts pointing at nothing -- and the
-- INNER JOIN in the post queries then hid them from the feed.
--
-- Also used to rescue posts orphaned by the delete that runs first when the
-- fallback category is the one being deleted, since the replacement row is
-- inserted under a fresh id.
--
-- The affected ids come back because a cached PostRow embeds the category name
-- and colour, so every one of these has to have its cache entry dropped.
UPDATE posts
SET category_id = $2
WHERE category_id = $1
RETURNING id;

-- name: ListPostIdsByCategory :many
-- Renaming or recolouring a category changes the name and colour embedded in
-- every cached PostRow of its posts, so the same invalidation is needed even
-- though no post row in the database changed.
SELECT id
FROM posts
WHERE category_id = $1;
