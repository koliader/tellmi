-- Reverses 000009_user_avatar_meta. The columns go in one statement; the comment
-- is dropped with them and does not need naming.
ALTER TABLE "users"
  DROP COLUMN IF EXISTS "avatar_updated_at",
  DROP COLUMN IF EXISTS "has_avatar";
