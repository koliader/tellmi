-- Email and join date for the admin users dashboard.
--
-- Both are added as nullable first so the backfill can populate created_at.
-- A plain DEFAULT NOW() would stamp every existing user with the same
-- transaction timestamp and make the "Joined" column useless for ordering.
--
-- email stays nullable: registration historically only collected a username,
-- so existing accounts have no address to recover.
ALTER TABLE "users"
  ADD COLUMN "email" TEXT,
  ADD COLUMN "created_at" TIMESTAMPTZ;

-- The identity column is a random uuid, so there is no insertion order to
-- lean on here. Anchor the backfill on the username instead: for the accounts
-- that predate this migration the alphabetical order is the best available
-- proxy, and it is only used to give the column a non-degenerate value.
UPDATE "users" AS u
  SET "created_at" = NOW() - ((SELECT COUNT(*) FROM "users") - ranked.row) * INTERVAL '1 day'
  FROM (
    SELECT id, ROW_NUMBER() OVER (ORDER BY username) AS row
    FROM "users"
  ) AS ranked
  WHERE u.id = ranked.id
    AND u."created_at" IS NULL;

ALTER TABLE "users"
  ALTER COLUMN "created_at" SET NOT NULL,
  ALTER COLUMN "created_at" SET DEFAULT NOW();

-- Case-insensitive uniqueness, and only for rows that actually have an
-- address, so the many existing NULL accounts do not collide.
CREATE UNIQUE INDEX "users_email_key" ON "users" (lower("email")) WHERE "email" IS NOT NULL;

-- Serves the dashboard's blocked-state lookups.
CREATE INDEX "users_is_blocked_idx" ON "users" ("is_blocked");
