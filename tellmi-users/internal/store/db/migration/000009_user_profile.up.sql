-- Profile fields a member owns and can edit about themselves.
--
-- `bio` is free text shown on the profile. 500 characters is a paragraph, which
-- is what a "bio" is; the cap exists to stop someone pasting an essay into a
-- field that renders in a sidebar.
--
-- `avatar` holds the image bytes rather than a path. A path would mean either a
-- shared filesystem between the gateway and this service (which breaks the
-- moment either runs in its own container) or an object store, and neither is
-- worth a dependency for a few hundred kilobytes per user. The bytes are capped
-- at 512KB in the service, and the client downsamples to 256x256 before upload,
-- so a row stays small enough that `SELECT *` on the users table is still cheap.
--
-- `avatar_updated_at` exists so the served image can carry a stable ETag. The
-- bytes change when the avatar changes, and a content hash over a bytea column
-- would mean reading the whole blob to answer a conditional request.
--
-- Deliberately NOT replicated to tellmi_posts. That table is a denormalised
-- projection used to render post and comment rows, and nothing there displays a
-- bio or an avatar today. Adding the columns would put a blob in the hot path of
-- every feed query for no current reader; if posts start showing avatars, the
-- replica should carry a small derived thumbnail, not this.
ALTER TABLE "users"
  ADD COLUMN "bio" text,
  ADD COLUMN "avatar" bytea,
  ADD COLUMN "avatar_updated_at" timestamptz;

-- Enforces the cap in the database as well as the service, so a future writer
-- that forgets the service check cannot store an unbounded blob.
ALTER TABLE "users"
  ADD CONSTRAINT "users_avatar_size_check"
  CHECK ("avatar" IS NULL OR octet_length("avatar") <= 524288);

ALTER TABLE "users"
  ADD CONSTRAINT "users_bio_length_check"
  CHECK ("bio" IS NULL OR char_length("bio") <= 500);
