DROP INDEX IF EXISTS "posts_title_trgm_idx";
DROP INDEX IF EXISTS "posts_category_id_idx";
DROP INDEX IF EXISTS "posts_created_at_id_idx";
DROP INDEX IF EXISTS "comments_post_id_idx";

ALTER TABLE "posts"
  DROP COLUMN IF EXISTS "created_at";
