-- Soft delete, so a deleted post can be brought back.
--
-- A hard delete cannot be undone: recreating the row mints a new id, drops every
-- comment on it, and breaks any link already shared to the old id. Since the
-- mistake this is here for is "I deleted the wrong post", a restore has to
-- reproduce the post exactly, and only the row itself can do that.
--
-- NULL means live. There is no CHECK constraint because the column is the whole
-- state: non-NULL is deleted, NULL is live, and there is no third combination
-- to constrain. Every query filters on `deleted_at IS NULL`.
--
-- NULL as the default also means the migration needs no backfill -- every
-- existing post is live, and reads as such immediately.
--
-- Deliberately not propagated to the replica. The posts service is the only
-- writer of this table, and there is no second copy of it to keep in step.
ALTER TABLE "posts"
  ADD COLUMN "deleted_at" timestamptz;
