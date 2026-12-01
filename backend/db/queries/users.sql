-- name: CreateUser :one
INSERT INTO users (email, password_hash, name, role)
VALUES (@email, @password_hash, @name, @role)
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = @id;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = @email;

-- name: ListUsers :many
SELECT * FROM users
ORDER BY created_at DESC, id
LIMIT @lim OFFSET @off;

-- name: CountUsers :one
SELECT count(*) FROM users;

-- name: UpdateUser :one
-- Partial update: NULL params leave the column unchanged.
UPDATE users SET
    email         = COALESCE(sqlc.narg('email'), email),
    name          = COALESCE(sqlc.narg('name'), name),
    role          = COALESCE(sqlc.narg('role'), role),
    password_hash = COALESCE(sqlc.narg('password_hash'), password_hash)
WHERE id = @id
RETURNING *;

-- name: DeleteUser :execrows
DELETE FROM users WHERE id = @id;
