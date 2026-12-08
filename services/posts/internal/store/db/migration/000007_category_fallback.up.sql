-- Deleting a category used to orphan its posts: `posts.category_id` has no
-- foreign key (dropped in 000002 so the RabbitMQ-fed projections can arrive out
-- of order), and the post queries join `categories` with an INNER JOIN, so an
-- orphaned post silently disappeared from the feed with no error anywhere.
--
-- Introduce a reserved fallback category and adopt any posts that are already
-- orphaned. The application resolves this row by name, so the id is whatever
-- the identity column hands out and nothing outside this migration hardcodes it.
--
-- Seeding it here just makes it available in the UI straight away; it is not
-- load-bearing. An admin may delete it like any other category, and the next
-- category deletion recreates it on demand.
INSERT INTO "categories" ("name", "color")
VALUES ('Unknown', '#71717a')
ON CONFLICT ("name") DO NOTHING;

-- Repair posts orphaned by a category deleted before this migration ran.
UPDATE "posts" AS p
SET "category_id" = (SELECT "id" FROM "categories" WHERE "name" = 'Unknown')
WHERE NOT EXISTS (
  SELECT 1 FROM "categories" AS c WHERE c."id" = p."category_id"
);
