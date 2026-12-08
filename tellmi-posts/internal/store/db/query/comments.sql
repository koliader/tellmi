-- name: CreateComment :one
INSERT INTO comments (
    comment,
    post_id,
    user_id
) VALUES (
    $1, $2, $3
) RETURNING *;

-- name: ListCommentsByPost :many
-- The user and category tables are projections fed by RabbitMQ events, so a row
-- can be missing or arrive late. Joining them with INNER JOIN silently dropped
-- the entire comment whenever the commenter's projection row was absent, leaving
-- the thread looking empty with no error anywhere. LEFT JOIN keeps the comment
-- visible and falls back to a placeholder name. `posts` is the comment's own
-- parent and is expected to exist, so it stays an INNER JOIN.
--
-- updated_at is projected so the client can show an "edited" marker; zero means
-- the comment has never been edited, which is the common case.
SELECT
    c.id,
    c.comment,
    c.post_id,
    c.user_id,
    c.created_at,
    c.updated_at,
    COALESCE(NULLIF(cu.username, ''), 'Unknown user')::text  AS commenter_username,
    -- Avatar metadata mirrored from the users service, not the bytes. COALESCEd so
    -- a member whose event has not arrived yet reads as "no avatar" rather than
    -- dropping the comment out of the LEFT JOIN.
    COALESCE(cu.has_avatar, false)                         AS commenter_has_avatar,
    cu.avatar_updated_at                                   AS commenter_avatar_updated_at,
    p.title,
    p.description,
    p.created_at  AS post_created_at,
    p.user_id     AS post_author_id,
    COALESCE(NULLIF(pu.username, ''), 'Unknown user')::text  AS post_author_username,
    COALESCE(pu.has_avatar, false)                         AS post_author_has_avatar,
    pu.avatar_updated_at                                   AS post_author_avatar_updated_at,
    COALESCE(cat.id, 0)::bigint                           AS category_id,
    COALESCE(cat.name, '')::text                          AS category_name,
    COALESCE(cat.color, '')::text                         AS category_color
FROM comments c
    -- The parent must be live. A thread on a soft-deleted post is not readable, so
    -- editing a comment on one is impossible by the same route that made it
    -- invisible. Applies to the profile listing too: a deleted thread should stop
    -- counting towards a member's comment total, or the tab would keep showing
    -- replies nobody can open.
    JOIN posts p            ON p.id = c.post_id AND p.deleted_at IS NULL
    LEFT JOIN users cu      ON cu.id = c.user_id     -- comment author
    LEFT JOIN users pu      ON pu.id = p.user_id     -- post author
    LEFT JOIN categories cat ON cat.id = p.category_id
WHERE c.post_id = $1
ORDER BY c.created_at, c.id;

-- name: GetComment :one
-- The parent join carries the same liveness filter, so a comment on a
-- soft-deleted post is not editable.
SELECT
    c.id,
    c.comment,
    c.post_id,
    c.user_id,
    c.created_at,
    c.updated_at
FROM comments c
    JOIN posts p ON p.id = c.post_id AND p.deleted_at IS NULL
WHERE c.id = $1;

-- name: EditComment :one
-- Stamps updated_at only when the text actually differs.
--
-- The guard is the point. Without it, opening the edit box and saving unchanged --
-- which is what most people do after a stray keystroke -- would leave a comment
-- claiming to have been edited when no reader could tell what changed, and the
-- "edited" marker would stop meaning anything.
--
-- `IS DISTINCT FROM` rather than `<>` because either side may be NULL, and NULL
-- never compares equal to anything under `<>`.
--
-- The new text appears twice, once in the SET and once in the comparison, so both
-- uses are cast to text and so is the column compared against. Casting one use
-- and not the other is what produced "inconsistent types deduced for parameter
-- $1": Postgres deduces a parameter used in two places as two separate types and
-- rejects the statement.
UPDATE comments
SET
    comment    = sqlc.arg(new_comment)::text,
    updated_at = CASE
        WHEN comment::text IS DISTINCT FROM sqlc.arg(new_comment)::text
            THEN now()
        ELSE updated_at
    END
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: DeleteComment :exec
DELETE FROM comments
WHERE id = $1;

-- name: ListCommentsByUser :many
-- Every comment one member has written, newest first, for the comments tab on a
-- profile.
--
-- Shaped like ListCommentsByPost, including the same LEFT JOINs, because the same
-- projection tables can be missing a row or arrive late. An INNER JOIN on the
-- commenter here would drop the member's own comments whenever their projection
-- was absent -- the tab would silently under-report, which is the one thing a
-- page counting your own activity must never do.
--
-- The post title comes along so the row is self-describing: a comment on its own
-- says nothing about which thread it belongs to.
SELECT
    c.id,
    c.comment,
    c.post_id,
    c.user_id,
    c.created_at,
    c.updated_at,
    COALESCE(NULLIF(cu.username, ''), 'Unknown user')::text  AS commenter_username,
    COALESCE(cu.has_avatar, false)                         AS commenter_has_avatar,
    cu.avatar_updated_at                                   AS commenter_avatar_updated_at,
    p.title,
    p.description,
    p.created_at  AS post_created_at,
    p.user_id     AS post_author_id,
    COALESCE(NULLIF(pu.username, ''), 'Unknown user')::text  AS post_author_username,
    COALESCE(pu.has_avatar, false)                         AS post_author_has_avatar,
    pu.avatar_updated_at                                   AS post_author_avatar_updated_at,
    COALESCE(cat.id, 0)::bigint                           AS category_id,
    COALESCE(cat.name, '')::text                          AS category_name,
    COALESCE(cat.color, '')::text                         AS category_color
FROM comments c
    JOIN posts p            ON p.id = c.post_id AND p.deleted_at IS NULL
    LEFT JOIN users cu      ON cu.id = c.user_id
    LEFT JOIN users pu      ON pu.id = p.user_id
    LEFT JOIN categories cat ON cat.id = p.category_id
WHERE c.user_id = sqlc.narg(user_id)::uuid
ORDER BY c.created_at DESC, c.id DESC
LIMIT sqlc.arg(page_limit)
OFFSET sqlc.arg(page_offset);

-- name: CountCommentsByUser :one
-- Mirrors ListCommentsByUser's filter so the total matches what can be paged.
SELECT COUNT(*)::bigint
FROM comments c
    JOIN posts p            ON p.id = c.post_id AND p.deleted_at IS NULL
    LEFT JOIN users cu      ON cu.id = c.user_id
    LEFT JOIN users pu      ON pu.id = p.user_id
    LEFT JOIN categories cat ON cat.id = p.category_id
WHERE c.user_id = sqlc.narg(user_id)::uuid;
