-- Reverses 000011_comment_updated_at. The values are history rather than state:
-- nothing reads them to decide what a comment is, so dropping the column loses a
-- record of when things changed and nothing else.
ALTER TABLE "comments" DROP COLUMN IF EXISTS "updated_at";
