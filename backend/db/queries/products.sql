-- name: CreateProduct :one
INSERT INTO products (name, description, category_id, material, style, length_cm, width_cm,
                      base_price, cost_price, image_url)
VALUES (@name, @description, sqlc.narg('category_id'), @material, @style, sqlc.narg('length_cm'), sqlc.narg('width_cm'),
        @base_price, @cost_price, sqlc.narg('image_url'))
RETURNING *;

-- name: GetProduct :one
SELECT * FROM products WHERE id = @id;

-- name: ListProducts :many
-- Optional filters are NULL when not supplied. sort is whitelisted in the service.
SELECT p.*,
       (SELECT count(*) FROM product_variants v WHERE v.product_id = p.id)::int                AS variant_count,
       (SELECT COALESCE(sum(v.quantity_on_hand), 0) FROM product_variants v
         WHERE v.product_id = p.id)::int                                                       AS units_in_stock,
       EXISTS (SELECT 1 FROM product_variants v
               WHERE v.product_id = p.id AND v.quantity_on_hand <= v.reorder_level)            AS has_low_stock
FROM products p
WHERE (sqlc.narg('search')::text IS NULL
        OR p.name ILIKE '%' || sqlc.narg('search') || '%'
        OR sqlc.narg('search') <% p.name)  -- trigram word similarity: typo-tolerant
  AND (sqlc.narg('material')::text    IS NULL OR p.material    = sqlc.narg('material'))
  AND (sqlc.narg('style')::text       IS NULL OR p.style       = sqlc.narg('style'))
  AND (sqlc.narg('category_id')::uuid IS NULL OR p.category_id = sqlc.narg('category_id'))
  AND (sqlc.narg('is_active')::bool   IS NULL OR p.is_active   = sqlc.narg('is_active'))
  AND (NOT @low_stock_only::bool OR EXISTS (
          SELECT 1 FROM product_variants v
          WHERE v.product_id = p.id AND v.quantity_on_hand <= v.reorder_level))
ORDER BY
    CASE WHEN @sort::text = 'name'        THEN p.name       END ASC,
    CASE WHEN @sort::text = '-name'       THEN p.name       END DESC,
    CASE WHEN @sort::text = 'created_at'  THEN p.created_at END ASC,
    CASE WHEN @sort::text = '-created_at' THEN p.created_at END DESC,
    CASE WHEN @sort::text = 'base_price'  THEN p.base_price END ASC,
    CASE WHEN @sort::text = '-base_price' THEN p.base_price END DESC,
    p.name, p.id
LIMIT @lim OFFSET @off;

-- name: CountProducts :one
SELECT count(*) FROM products p
WHERE (sqlc.narg('search')::text IS NULL
        OR p.name ILIKE '%' || sqlc.narg('search') || '%'
        OR sqlc.narg('search') <% p.name)  -- trigram word similarity: typo-tolerant
  AND (sqlc.narg('material')::text    IS NULL OR p.material    = sqlc.narg('material'))
  AND (sqlc.narg('style')::text       IS NULL OR p.style       = sqlc.narg('style'))
  AND (sqlc.narg('category_id')::uuid IS NULL OR p.category_id = sqlc.narg('category_id'))
  AND (sqlc.narg('is_active')::bool   IS NULL OR p.is_active   = sqlc.narg('is_active'))
  AND (NOT @low_stock_only::bool OR EXISTS (
          SELECT 1 FROM product_variants v
          WHERE v.product_id = p.id AND v.quantity_on_hand <= v.reorder_level));

-- name: UpdateProduct :one
-- Partial update: NULL params leave the column unchanged.
-- clear_category / clear_image_url explicitly set those nullable columns to NULL.
UPDATE products SET
    name        = COALESCE(sqlc.narg('name'), name),
    description = COALESCE(sqlc.narg('description'), description),
    category_id = CASE WHEN @clear_category::bool THEN NULL
                       ELSE COALESCE(sqlc.narg('category_id'), category_id) END,
    material    = COALESCE(sqlc.narg('material'), material),
    style       = COALESCE(sqlc.narg('style'), style),
    length_cm   = COALESCE(sqlc.narg('length_cm'), length_cm),
    width_cm    = COALESCE(sqlc.narg('width_cm'), width_cm),
    base_price  = COALESCE(sqlc.narg('base_price'), base_price),
    cost_price  = COALESCE(sqlc.narg('cost_price'), cost_price),
    image_url   = CASE WHEN @clear_image_url::bool THEN NULL
                       ELSE COALESCE(sqlc.narg('image_url'), image_url) END,
    is_active   = COALESCE(sqlc.narg('is_active'), is_active)
WHERE id = @id
RETURNING *;

-- name: SoftDeleteProduct :execrows
UPDATE products SET is_active = false WHERE id = @id AND is_active;
