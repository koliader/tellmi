-- Per-author reads: a member's posts (ListPosts with userId, ListPostIdsByUser)
-- and comments (ListCommentsByUser, CountCommentsByUser) filter by user_id and
-- sort newest first, so the index carries the same order.
CREATE INDEX IF NOT EXISTS "posts_user_id_created_at_idx"
  ON "posts" ("user_id", "created_at" DESC, "id" DESC);
CREATE INDEX IF NOT EXISTS "comments_user_id_created_at_idx"
  ON "comments" ("user_id", "created_at" DESC, "id" DESC);

-- comments_post_id_created_at_idx starts with post_id, so it already serves
-- every lookup this one did.
DROP INDEX IF EXISTS "comments_post_id_idx";
