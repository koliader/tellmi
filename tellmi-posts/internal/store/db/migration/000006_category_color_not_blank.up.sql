-- `categories.color` was already NOT NULL, but nothing stopped an empty
-- string being stored. Because the protobuf field has `omitempty`, an empty
-- color is omitted from the JSON response entirely, so clients receive no
-- color at all and any component that assumes one crashes.
--
-- Backfill the existing blanks, give the column a default so inserts that omit
-- a color still get a real value, and add a CHECK so it cannot regress.
UPDATE "categories"
  SET "color" = '#71717a'
  WHERE color IS NULL OR btrim(color) = '';

ALTER TABLE "categories"
  ALTER COLUMN "color" SET DEFAULT '#71717a';

-- Rejects both empty and whitespace-only colors, which the plain NOT NULL
-- constraint allowed.
ALTER TABLE "categories"
  ADD CONSTRAINT "categories_color_not_blank" CHECK (btrim(color) <> '');
