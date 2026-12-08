ALTER TABLE "categories"
  DROP CONSTRAINT IF EXISTS "categories_color_not_blank";

ALTER TABLE "categories"
  ALTER COLUMN "color" DROP DEFAULT;
