-- Only reversible while nothing points at the fallback. Once a post has been
-- reassigned here, its original category is gone and there is nothing to move it
-- back to, so the row is deliberately left in place rather than cascading.
DELETE FROM "categories"
WHERE "name" = 'Unknown'
  AND NOT EXISTS (
    SELECT 1 FROM "posts" WHERE "category_id" = "categories"."id"
  );
