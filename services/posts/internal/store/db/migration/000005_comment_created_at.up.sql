-- Creation timestamp for comments, so a comment thread can show relative
-- times ("45 minutes ago") the same way posts do.
--
-- Added as nullable first so the backfill can stagger existing rows; a plain
-- DEFAULT NOW() would give every pre-existing comment the same transaction
-- timestamp and make the thread ordering degenerate.
ALTER TABLE "comments"
  ADD COLUMN "created_at" TIMESTAMPTZ;

-- The identity column tracks insertion order, so anchoring on MAX(id) makes
-- created_at increase with id and keeps every timestamp at or before NOW().
UPDATE "comments" AS c
  SET "created_at" = NOW() - ((SELECT MAX(q.id) FROM "comments" AS q) - c.id) * INTERVAL '10 minutes'
  WHERE c."created_at" IS NULL;

ALTER TABLE "comments"
  ALTER COLUMN "created_at" SET NOT NULL,
  ALTER COLUMN "created_at" SET DEFAULT NOW();

-- Serves "comments of this post, oldest first".
CREATE INDEX "comments_post_id_created_at_idx"
  ON "comments" ("post_id", "created_at");
