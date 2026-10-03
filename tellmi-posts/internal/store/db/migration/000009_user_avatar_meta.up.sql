-- Whether a member has an avatar, and when it last changed.
--
-- Metadata only. The image bytes stay in tellmi_users and are fetched on demand
-- from /avatars/:id; replicating them would put a blob in the hot path of every
-- feed query and every cached PostRow, for a picture that is 32x32 in the UI.
--
-- Two columns rather than a boolean alone, because the client builds the avatar
-- URL with a cache-busting version and the API serves it with a 24h
-- Cache-Control. Without the timestamp a replaced avatar would stay in a browser
-- cache for a day with no way to name a new URL for it.
--
-- Synced by the existing UserUpdated event, which already carries renames; avatar
-- writes publish the same event.
--
-- Nullable rather than NOT NULL DEFAULT false so this migration is a pure
-- addition: existing rows read as "no avatar", which is the truth for every
-- member who has not uploaded one, and no backfill is needed.
ALTER TABLE "users"
  ADD COLUMN "has_avatar" boolean,
  ADD COLUMN "avatar_updated_at" timestamptz;

-- Kept in step with the posts service's own notFound handling rather than
-- constrained here: the column is written by an event consumer, and a row whose
-- event never arrived should read as "unknown avatar" rather than be rejected.
COMMENT ON COLUMN "users"."has_avatar" IS
  'Mirrors tellmi_users.users.avatar_updated_at being non-null. NULL means the member has no avatar, or that no event has arrived yet.';
