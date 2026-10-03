-- name: CreatePost :one
INSERT INTO posts (
  title,
  description,
  user_id,
  category_id
) VALUES (
  $1, $2, $3, $4
) RETURNING *;

-- name: ListPosts :many
-- A page of posts, filtered by an optional search over the title and author and
-- an optional category, ordered newest- or oldest-first.
--
-- `comments_count` is a correlated subquery rather than a join over a
-- GROUP BY of the whole comments table: being correlated to p.id it is only
-- evaluated for the rows that survive LIMIT, so it counts comments for one
-- page of posts instead of aggregating every comment in the database, and it
-- avoids the N+1 roundtrip of counting per post in the service layer.
SELECT
  p.id,
  p.title,
  p.description,
  p.created_at,
  u.id AS user_id,
  u.username,
  -- Avatar metadata mirrored from the users service. The bytes are not
  -- replicated; the client fetches them from /avatars/:id using this timestamp as
  -- a cache-busting version. COALESCEd so a member whose event has not arrived
  -- yet reads as "no avatar" -- the same answer as a member who never uploaded
  -- one -- rather than dropping the post out of the join.
  COALESCE(u.has_avatar, false)         AS user_has_avatar,
  u.avatar_updated_at                   AS user_avatar_updated_at,
  c.id AS category_id,
  c.name AS category_name,
  c.color AS category_color,
  (SELECT COUNT(*)::bigint FROM comments AS cm WHERE cm.post_id = p.id) AS comments_count
FROM posts AS p
JOIN users AS u ON p.user_id = u.id
JOIN categories AS c ON p.category_id = c.id
WHERE
  /*
   * One search box over the title and the author.
   *
   * Matching the author is what makes "everything I wrote" findable, which is the
   * single most common thing someone looks for on a board: their own name and
   * the name of a person whose posts they are trying to find. Matching only the
   * title meant both were impossible without an id.
   *
   * OR rather than two separate modes on purpose. A visitor who types a name into
   * a box labelled "search" means that name, and a dropdown to say which field
   * would be a question nobody reads the answer to. The label on the box says both
   * fields are searched, so the behaviour is stated where it is used.
   *
   * The author side cannot use COALESCE: u.username is part of an INNER JOIN, so
   * it is never null for a row that survives the join, and wrapping it would only
   * hide a genuine problem.
   */
  -- Soft-deleted posts are invisible to every read. Stated per query rather than
  -- in a view, because a view that hides rows makes `SELECT *` and the admin
  -- tooling quietly disagree about how many posts exist.
  p.deleted_at IS NULL
  AND (sqlc.narg(search)::text IS NULL
    OR p.title ILIKE '%' || sqlc.narg(search)::text || '%'
    OR u.username ILIKE '%' || sqlc.narg(search)::text || '%')
  AND (sqlc.narg(category_id)::bigint IS NULL OR p.category_id = sqlc.narg(category_id)::bigint)
  -- One member's posts, for a profile page. NULL means no author filter, so an
  -- absent userId is "everyone" rather than "nobody" -- the same convention the
  -- other two filters use, and the reason a client that omits it is unaffected.
  AND (sqlc.narg(user_id)::uuid IS NULL OR p.user_id = sqlc.narg(user_id)::uuid)
ORDER BY
  CASE WHEN sqlc.arg(sort_order)::text = 'oldest' THEN p.created_at END ASC,
  CASE WHEN sqlc.arg(sort_order)::text = 'newest' THEN p.created_at END DESC,
  p.id DESC
LIMIT sqlc.arg(page_limit)
OFFSET sqlc.arg(page_offset);

-- name: CountPosts :one
-- Total number of posts matching the same filters as ListPosts, so the client
-- can render a total count and a page count.
--
-- The joins must mirror ListPosts exactly. A post can reference a user or a
-- category that no longer exists, because the foreign keys were dropped in
-- migration 000002; the inner joins then hide those rows from the page, and
-- counting `posts` on its own would report a total larger than the number of
-- rows that can actually be paginated through.
SELECT COUNT(*)::bigint
FROM posts AS p
JOIN users AS u ON p.user_id = u.id
JOIN categories AS c ON p.category_id = c.id
WHERE
  /*
   * One search box over the title and the author.
   *
   * Matching the author is what makes "everything I wrote" findable, which is the
   * single most common thing someone looks for on a board: their own name and
   * the name of a person whose posts they are trying to find. Matching only the
   * title meant both were impossible without an id.
   *
   * OR rather than two separate modes on purpose. A visitor who types a name into
   * a box labelled "search" means that name, and a dropdown to say which field
   * would be a question nobody reads the answer to. The label on the box says both
   * fields are searched, so the behaviour is stated where it is used.
   *
   * The author side cannot use COALESCE: u.username is part of an INNER JOIN, so
   * it is never null for a row that survives the join, and wrapping it would only
   * hide a genuine problem.
   */
  -- Soft-deleted posts are invisible to every read. Stated per query rather than
  -- in a view, because a view that hides rows makes `SELECT *` and the admin
  -- tooling quietly disagree about how many posts exist.
  p.deleted_at IS NULL
  AND (sqlc.narg(search)::text IS NULL
    OR p.title ILIKE '%' || sqlc.narg(search)::text || '%'
    OR u.username ILIKE '%' || sqlc.narg(search)::text || '%')
  AND (sqlc.narg(category_id)::bigint IS NULL OR p.category_id = sqlc.narg(category_id)::bigint)
  AND (sqlc.narg(user_id)::uuid IS NULL OR p.user_id = sqlc.narg(user_id)::uuid);

-- name: GetPostByID :one
SELECT
  p.id,
  p.title,
  p.description,
  p.created_at,
  u.id AS user_id,
  u.username,
  -- Avatar metadata mirrored from the users service. The bytes are not
  -- replicated; the client fetches them from /avatars/:id using this timestamp as
  -- a cache-busting version. COALESCEd so a member whose event has not arrived
  -- yet reads as "no avatar" -- the same answer as a member who never uploaded
  -- one -- rather than dropping the post out of the join.
  COALESCE(u.has_avatar, false)         AS user_has_avatar,
  u.avatar_updated_at                   AS user_avatar_updated_at,
  c.id AS category_id,
  c.name AS category_name,
  c.color AS category_color,
  (SELECT COUNT(*)::bigint FROM comments AS cm WHERE cm.post_id = p.id) AS comments_count
FROM posts AS p
JOIN users AS u ON p.user_id = u.id
JOIN categories AS c ON p.category_id = c.id
-- A soft-deleted post is NotFound, not Forbidden. The question is whether it is
-- there, and distinguishing the two would leak that an id was ever used at all.
WHERE p.id = $1 AND p.deleted_at IS NULL;

-- name: EditPost :one
UPDATE posts
SET title = $2,
description = $3,
category_id = $4
WHERE id = $1
RETURNING *;

-- name: DeletePost :one
-- A stamp, not a DELETE.
--
-- `now()` rather than a passed-in value, so the deletion is timed by the same
-- clock that stamped created_at; two clocks would make a restored-and-reordered
-- timeline subtly wrong.
--
-- Returns the row so the service can invalidate exactly the caches that held it,
-- and so deleting something already gone is a distinguishable no-op rather than a
-- silent success.
UPDATE posts
SET deleted_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: RestorePost :one
-- Undoes a soft delete.
--
-- Scoped to `deleted_at IS NOT NULL` so it cannot "restore" a live post, which
-- would be a no-op at best and would at worst stamp a deletion time onto a post
-- that is currently on screen.
UPDATE posts
SET deleted_at = NULL
WHERE id = $1 AND deleted_at IS NOT NULL
RETURNING *;

-- name: GetPostIncludingDeleted :one
-- Reads a post whether or not it is soft-deleted.
--
-- Separate from GetPostByID rather than a flag on it, because the two have
-- opposite requirements: an ordinary read must not surface a deleted post, while
-- the restore path has to find exactly that row. A boolean parameter would mean
-- every call site had to remember to pass false, and the one that forgot would
-- quietly un-delete nothing while looking like it worked.
SELECT
  p.id,
  p.user_id,
  p.category_id,
  p.title,
  p.description,
  p.created_at,
  p.deleted_at
FROM posts AS p
WHERE p.id = $1;
