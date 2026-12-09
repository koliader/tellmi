CREATE INDEX IF NOT EXISTS "comments_post_id_idx" ON "comments" ("post_id");
DROP INDEX IF EXISTS "comments_user_id_created_at_idx";
DROP INDEX IF EXISTS "posts_user_id_created_at_idx";
