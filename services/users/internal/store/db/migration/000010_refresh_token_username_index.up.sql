-- Logout and blocking delete a member's refresh tokens by username
-- (DeleteRefreshTokensByUsername, DeleteRefreshTokensByUserId).
CREATE INDEX IF NOT EXISTS "refresh_tokens_username_idx" ON "refresh_tokens" ("username");

-- No query filters or sorts users by is_blocked; IsUserBlocked looks up by id.
DROP INDEX IF EXISTS "users_is_blocked_idx";
