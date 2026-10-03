-- Reverses 000010_post_soft_delete.
--
-- Rows that were soft-deleted are removed rather than revived: this is the
-- "down" path, and a migration rollback that resurrected deleted posts would
-- republish content someone deliberately took down.
DELETE FROM posts WHERE deleted_at IS NOT NULL;
ALTER TABLE "posts" DROP COLUMN IF EXISTS "deleted_at";
