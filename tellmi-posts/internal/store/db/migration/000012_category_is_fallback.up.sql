-- Marks the reserved category that deleted posts fall into.
--
-- The API needs to know which one it is, and it is currently only identifiable by
-- the name "Unknown". A client filtering that out would be matching on a
-- user-visible string, which is two problems: the name could be reworded and the
-- filtering would silently stop working, and it is not obviously a special row to
-- someone reading the code.
--
-- A boolean says it structurally. Set once, here, rather than derived at read time
-- so every consumer agrees on the same row.
--
-- Nullable rather than NOT NULL DEFAULT false so no backfill is needed: existing
-- rows read as "not the fallback", and the row below is the one that is.
ALTER TABLE "categories"
  ADD COLUMN "is_fallback" boolean;

UPDATE "categories"
SET is_fallback = true
WHERE name = 'Unknown';

-- At most one fallback, ever.
--
-- A partial unique index rather than a CHECK constraint: a CHECK is evaluated per
-- row and cannot express "no *other* row has this set", so every row here would
-- have to assert it is the only one, which the database cannot verify. Indexing the
-- constant `true` over just the flagged rows is what actually makes a second
-- fallback a conflict.
CREATE UNIQUE INDEX "categories_single_fallback"
  ON "categories" ((true))
  WHERE "is_fallback";
