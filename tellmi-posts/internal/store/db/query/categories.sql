-- name: CreateCategory :one
INSERT INTO categories (
  name,
  color
) VALUES (
  $1, $2
) RETURNING *;

-- name: ListCategories :many
SELECT * FROM categories;

-- name: GetCategoryById :one
SELECT * FROM categories
WHERE id = $1;

-- name: EditCategory :exec
UPDATE categories
SET name = $2,
color = $3
WHERE id = $1;

-- name: DeleteCategory :exec
DELETE FROM categories
WHERE id = $1;
