-- Reverses 000009_user_profile. The constraints go first because they are
-- defined in terms of the columns being dropped; dropping the columns would
-- take them with it, but the ordering keeps the intent explicit.
ALTER TABLE "users" DROP CONSTRAINT IF EXISTS "users_bio_length_check";
ALTER TABLE "users" DROP CONSTRAINT IF EXISTS "users_avatar_size_check";

ALTER TABLE "users"
  DROP COLUMN IF EXISTS "avatar_updated_at",
  DROP COLUMN IF EXISTS "avatar",
  DROP COLUMN IF EXISTS "bio";
