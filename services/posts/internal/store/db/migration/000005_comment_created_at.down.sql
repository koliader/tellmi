DROP INDEX IF EXISTS "comments_post_id_created_at_idx";

ALTER TABLE "comments"
  DROP COLUMN IF EXISTS "created_at";
