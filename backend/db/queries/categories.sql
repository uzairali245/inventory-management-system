-- name: CreateCategory :one
INSERT INTO categories (name) VALUES (@name) RETURNING *;

-- name: GetCategory :one
SELECT * FROM categories WHERE id = @id;

-- name: ListCategories :many
SELECT * FROM categories ORDER BY name;

-- name: UpdateCategory :one
UPDATE categories SET name = @name WHERE id = @id RETURNING *;

-- name: DeleteCategory :execrows
DELETE FROM categories WHERE id = @id;
