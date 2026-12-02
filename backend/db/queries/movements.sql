-- name: CreateMovement :one
INSERT INTO stock_movements (variant_id, user_id, type, quantity, unit_price, note)
VALUES (@variant_id, sqlc.narg('user_id'), @type, @quantity, sqlc.narg('unit_price'), @note)
RETURNING *;

-- name: GetMovement :one
SELECT * FROM stock_movements WHERE id = @id;

-- name: ListMovements :many
SELECT m.*,
       v.sku, v.colour_name, v.barcode, v.product_id,
       p.name AS product_name,
       u.name AS user_name
FROM stock_movements m
JOIN product_variants v ON v.id = m.variant_id
JOIN products p         ON p.id = v.product_id
LEFT JOIN users u       ON u.id = m.user_id
WHERE (sqlc.narg('variant_id')::uuid        IS NULL OR m.variant_id = sqlc.narg('variant_id'))
  AND (sqlc.narg('product_id')::uuid        IS NULL OR v.product_id = sqlc.narg('product_id'))
  AND (sqlc.narg('type')::text              IS NULL OR m.type       = sqlc.narg('type'))
  AND (sqlc.narg('from_time')::timestamptz  IS NULL OR m.created_at >= sqlc.narg('from_time'))
  AND (sqlc.narg('to_time')::timestamptz    IS NULL OR m.created_at <  sqlc.narg('to_time'))
ORDER BY m.created_at DESC, m.id
LIMIT @lim OFFSET @off;

-- name: CountMovements :one
SELECT count(*)
FROM stock_movements m
JOIN product_variants v ON v.id = m.variant_id
WHERE (sqlc.narg('variant_id')::uuid        IS NULL OR m.variant_id = sqlc.narg('variant_id'))
  AND (sqlc.narg('product_id')::uuid        IS NULL OR v.product_id = sqlc.narg('product_id'))
  AND (sqlc.narg('type')::text              IS NULL OR m.type       = sqlc.narg('type'))
  AND (sqlc.narg('from_time')::timestamptz  IS NULL OR m.created_at >= sqlc.narg('from_time'))
  AND (sqlc.narg('to_time')::timestamptz    IS NULL OR m.created_at <  sqlc.narg('to_time'));

-- name: GetMovementDetail :one
SELECT m.*,
       v.sku, v.colour_name, v.barcode, v.product_id,
       p.name AS product_name,
       u.name AS user_name
FROM stock_movements m
JOIN product_variants v ON v.id = m.variant_id
JOIN products p         ON p.id = v.product_id
LEFT JOIN users u       ON u.id = m.user_id
WHERE m.id = @id;

-- name: NetUnitsSold :one
-- Sales minus returns for one colour (the most that can still be returned).
SELECT COALESCE(-sum(quantity), 0)::int
FROM stock_movements
WHERE variant_id = @variant_id AND type IN ('sale', 'return');
