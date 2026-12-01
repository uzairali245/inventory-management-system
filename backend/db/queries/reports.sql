-- name: GetVariantStockSummary :one
SELECT * FROM variant_stock_summary WHERE variant_id = @variant_id;

-- name: ListStockSummaryByProduct :many
SELECT * FROM variant_stock_summary WHERE product_id = @product_id ORDER BY colour_name;

-- name: ReportSummary :one
-- Headline KPIs for the dashboard.
SELECT
    (SELECT count(*) FROM product_variants)::int                                   AS sku_count,
    (SELECT COALESCE(sum(quantity_on_hand), 0) FROM product_variants)::int         AS units_in_stock,
    (SELECT COALESCE(sum(v.quantity_on_hand * p.cost_price), 0)
       FROM product_variants v JOIN products p ON p.id = v.product_id)::numeric(12,2) AS stock_value,
    (SELECT count(*) FROM product_variants
      WHERE quantity_on_hand <= reorder_level)::int                                 AS low_stock_count,
    COALESCE(-sum(quantity) FILTER (WHERE created_at >= now() - interval '7 days'), 0)::int  AS units_sold_7d,
    COALESCE(-sum(quantity) FILTER (WHERE created_at >= now() - interval '30 days'), 0)::int AS units_sold_30d,
    COALESCE(sum(-quantity * unit_price) FILTER (WHERE created_at >= now() - interval '7 days'), 0)::numeric(12,2)  AS revenue_7d,
    COALESCE(sum(-quantity * unit_price) FILTER (WHERE created_at >= now() - interval '30 days'), 0)::numeric(12,2) AS revenue_30d
FROM stock_movements
WHERE type IN ('sale', 'return');

-- name: ReportLowStock :many
SELECT s.*, p.name AS product_name
FROM variant_stock_summary s
JOIN products p ON p.id = s.product_id
WHERE s.is_low_stock AND p.is_active
ORDER BY (s.units_left::float / GREATEST(s.reorder_level, 1)), s.sku;

-- name: ReportTopSellingColours :many
SELECT v.id AS variant_id, v.sku, v.colour_name, v.colour_hex, p.id AS product_id, p.name AS product_name,
       (-sum(m.quantity))::int                       AS units_sold,
       sum(-m.quantity * m.unit_price)::numeric(12,2) AS revenue
FROM stock_movements m
JOIN product_variants v ON v.id = m.variant_id
JOIN products p         ON p.id = v.product_id
WHERE m.type IN ('sale', 'return') AND m.created_at >= @since
GROUP BY v.id, p.id
ORDER BY units_sold DESC, revenue DESC
LIMIT @lim;

-- name: ReportTopSellingProducts :many
SELECT p.id AS product_id, p.name AS product_name,
       (-sum(m.quantity))::int                       AS units_sold,
       sum(-m.quantity * m.unit_price)::numeric(12,2) AS revenue
FROM stock_movements m
JOIN product_variants v ON v.id = m.variant_id
JOIN products p         ON p.id = v.product_id
WHERE m.type IN ('sale', 'return') AND m.created_at >= @since
GROUP BY p.id
ORDER BY units_sold DESC, revenue DESC
LIMIT @lim;

-- name: ReportDailySales :many
-- Sales-over-time chart: one row per day, zero-filled.
SELECT d::date AS day,
       COALESCE(-sum(m.quantity), 0)::int                       AS units_sold,
       COALESCE(sum(-m.quantity * m.unit_price), 0)::numeric(12,2) AS revenue
FROM generate_series(date_trunc('day', @since::timestamptz), date_trunc('day', now()), interval '1 day') AS d
LEFT JOIN stock_movements m
       ON m.type IN ('sale', 'return')
      AND m.created_at >= d AND m.created_at < d + interval '1 day'
GROUP BY d
ORDER BY d;
