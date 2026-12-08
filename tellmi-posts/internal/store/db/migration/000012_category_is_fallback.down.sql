-- Reverses 000012_category_is_fallback. The index and flag go; the row it marked
-- becomes an ordinary category again and is not deleted, because a post may already
-- be filed under it.
DROP INDEX IF EXISTS "categories_single_fallback";
ALTER TABLE "categories" DROP COLUMN IF EXISTS "is_fallback";
