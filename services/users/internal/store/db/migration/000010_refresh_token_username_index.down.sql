CREATE INDEX IF NOT EXISTS "users_is_blocked_idx" ON "users" ("is_blocked");
DROP INDEX IF EXISTS "refresh_tokens_username_idx";
