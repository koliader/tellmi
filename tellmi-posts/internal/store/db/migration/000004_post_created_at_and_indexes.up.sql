-- Creation timestamp, used to render relative times ("2 hours ago") and to
-- order the feed by recency instead of relying on the id sequence.
--
-- Added as nullable first so the backfill can stagger existing rows. A single
-- NOW() default would stamp every pre-existing row with the same transaction
-- timestamp, leaving all of them tied on created_at and making the ordering
-- degenerate.
ALTER TABLE "posts"
  ADD COLUMN "created_at" TIMESTAMPTZ;

-- The identity column tracks insertion order, so the highest id is the most
-- recently inserted row. Anchoring the backfill on MAX(id) makes created_at
-- increase with id and keeps every timestamp at or before NOW().
UPDATE "posts" AS p
  SET "created_at" = NOW() - ((SELECT MAX(q.id) FROM "posts" AS q) - p.id) * INTERVAL '1 hour'
  WHERE p."created_at" IS NULL;

ALTER TABLE "posts"
  ALTER COLUMN "created_at" SET NOT NULL,
  ALTER COLUMN "created_at" SET DEFAULT NOW();

-- Supports the correlated comment count on a page of posts. Without this the
-- per-row COUNT(*) degrades into a sequential scan of the comments table.
CREATE INDEX "comments_post_id_idx" ON "comments" ("post_id");

-- Supports the default (newest first) and reversed (oldest first) feed order.
CREATE INDEX "posts_created_at_id_idx" ON "posts" ("created_at" DESC, "id" DESC);

-- Supports filtering the feed by a single category.
CREATE INDEX "posts_category_id_idx" ON "posts" ("category_id");

-- Supports case-insensitive substring search on the title ("ILIKE '%term%'").
-- A plain btree index cannot serve a leading-wildcard match, so this uses the
-- trigram GIN index instead.
CREATE EXTENSION IF NOT EXISTS "pg_trgm";

CREATE INDEX "posts_title_trgm_idx" ON "posts" USING GIN ("title" gin_trgm_ops);
