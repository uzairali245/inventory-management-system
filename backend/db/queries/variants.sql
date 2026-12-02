-- name: CreateVariant :one
INSERT INTO product_variants (product_id, colour_name, colour_hex, sku, barcode, price_override, reorder_level)
VALUES (@product_id, @colour_name, @colour_hex, @sku, @barcode, sqlc.narg('price_override'), @reorder_level)
RETURNING *;

-- name: GetVariant :one
SELECT * FROM product_variants WHERE id = @id;

-- name: GetVariantForUpdate :one
-- Row lock taken before writing a stock movement, so concurrent sales serialise.
SELECT * FROM product_variants WHERE id = @id FOR UPDATE;

-- name: GetVariantByBarcodeForUpdate :one
SELECT * FROM product_variants WHERE barcode = @barcode FOR UPDATE;

-- name: ListVariants :many
-- Top-level colour search; a barcode scan is ListVariants(barcode=...).
SELECT v.*,
       p.name                                   AS product_name,
       p.is_active                              AS product_is_active,
       COALESCE(v.price_override, p.base_price) AS unit_price
FROM product_variants v
JOIN products p ON p.id = v.product_id
WHERE (sqlc.narg('product_id')::uuid IS NULL OR v.product_id = sqlc.narg('product_id'))
  AND (sqlc.narg('barcode')::text    IS NULL OR v.barcode    = sqlc.narg('barcode'))
  AND (sqlc.narg('sku')::text        IS NULL OR v.sku        = sqlc.narg('sku'))
  AND (sqlc.narg('colour')::text     IS NULL OR v.colour_name ILIKE '%' || sqlc.narg('colour') || '%')
  AND (NOT @low_stock_only::bool OR v.quantity_on_hand <= v.reorder_level)
ORDER BY v.sku
LIMIT @lim OFFSET @off;

-- name: CountVariants :one
SELECT count(*) FROM product_variants v
WHERE (sqlc.narg('product_id')::uuid IS NULL OR v.product_id = sqlc.narg('product_id'))
  AND (sqlc.narg('barcode')::text    IS NULL OR v.barcode    = sqlc.narg('barcode'))
  AND (sqlc.narg('sku')::text        IS NULL OR v.sku        = sqlc.narg('sku'))
  AND (sqlc.narg('colour')::text     IS NULL OR v.colour_name ILIKE '%' || sqlc.narg('colour') || '%')
  AND (NOT @low_stock_only::bool OR v.quantity_on_hand <= v.reorder_level);

-- name: ListVariantsByProductIDs :many
-- Batch-load colours for a page of products (avoids N+1 in the product list).
SELECT * FROM product_variants
WHERE product_id = ANY(@product_ids::uuid[])
ORDER BY product_id, colour_name;

-- name: UpdateVariant :one
-- Partial update; quantity_on_hand is deliberately not updatable here (use movements).
UPDATE product_variants SET
    colour_name    = COALESCE(sqlc.narg('colour_name'), colour_name),
    colour_hex     = COALESCE(sqlc.narg('colour_hex'), colour_hex),
    sku            = COALESCE(sqlc.narg('sku'), sku),
    barcode        = COALESCE(sqlc.narg('barcode'), barcode),
    price_override = CASE WHEN @clear_price_override::bool THEN NULL
                          ELSE COALESCE(sqlc.narg('price_override'), price_override) END,
    reorder_level  = COALESCE(sqlc.narg('reorder_level'), reorder_level)
WHERE id = @id
RETURNING *;

-- name: AdjustVariantQuantity :one
-- Applies a signed delta. The CHECK (quantity_on_hand >= 0) is the last line of
-- defence against overselling; the service checks first for a friendly 409.
UPDATE product_variants
SET quantity_on_hand = quantity_on_hand + @delta
WHERE id = @id
RETURNING *;

-- name: DeleteVariant :execrows
-- Fails with a FK violation if the colour has stock history (ledger is kept).
DELETE FROM product_variants WHERE id = @id;

-- name: GetVariantDetail :one
-- One colour with its ledger-derived stock figures and parent product.
SELECT s.*, p.name AS product_name, p.is_active AS product_is_active,
       v.price_override, v.created_at, v.updated_at
FROM variant_stock_summary s
JOIN product_variants v ON v.id = s.variant_id
JOIN products p         ON p.id = s.product_id
WHERE s.variant_id = @id;

-- name: LockVariant :one
-- Locks one colour row (not its product) for a stock movement and returns it
-- with the effective selling price.
SELECT v.*, p.name AS product_name, p.is_active AS product_is_active,
       COALESCE(v.price_override, p.base_price) AS unit_price
FROM product_variants v
JOIN products p ON p.id = v.product_id
WHERE v.id = @id
FOR UPDATE OF v;

-- name: LockVariantByBarcode :one
SELECT v.*, p.name AS product_name, p.is_active AS product_is_active,
       COALESCE(v.price_override, p.base_price) AS unit_price
FROM product_variants v
JOIN products p ON p.id = v.product_id
WHERE v.barcode = @barcode
FOR UPDATE OF v;
