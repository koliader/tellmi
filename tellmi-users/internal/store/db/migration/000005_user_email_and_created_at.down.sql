DROP INDEX IF EXISTS "users_is_blocked_idx";
DROP INDEX IF EXISTS "users_email_key";

ALTER TABLE "users"
  DROP COLUMN IF EXISTS "created_at",
  DROP COLUMN IF EXISTS "email";
