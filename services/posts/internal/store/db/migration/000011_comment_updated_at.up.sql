-- When a comment was last changed, so a reader can tell an edited thought from
-- the original.
--
-- NULL until the first edit, and that is a real state rather than "never touched":
-- a comment with no updated_at was never edited, while one with a timestamp was.
-- Defaulting the column to created_at on insert would make every comment look
-- edited from the moment it was written.
--
-- The EditComment query sets this only when the text actually differs, so
-- submitting an unchanged comment does not make it claim to have been revised.
ALTER TABLE "comments"
  ADD COLUMN "updated_at" timestamptz;
