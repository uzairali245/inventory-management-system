-- name: GetVariantStockSummary :one
SELECT * FROM variant_stock_summary WHERE variant_id = @variant_id;

-- name: ListStockSummaryByProduct :many
SELECT * FROM variant_stock_summary WHERE product_id = @product_id ORDER BY colour_name;

-- name: ReportSummary :one
-- Headline KPIs. Catalogue figures cover active products; sales figures cover
-- everything sold. Windows are rolling (last 7 / 30 days from now). Units
-- sold and revenue are net of returns.
WITH catalogue AS (
    SELECT count(*)::int                                                     AS sku_count,
           COALESCE(sum(v.quantity_on_hand), 0)::int                         AS units_in_stock,
           COALESCE(sum(v.quantity_on_hand * p.cost_price), 0)::numeric(12,2) AS stock_value,
           COALESCE(sum(v.quantity_on_hand * COALESCE(v.price_override, p.base_price)), 0)::numeric(12,2)
                                                                             AS retail_value,
           count(*) FILTER (WHERE v.quantity_on_hand <= v.reorder_level)::int AS low_stock_count,
           count(*) FILTER (WHERE v.quantity_on_hand = 0)::int               AS out_of_stock_count
    FROM product_variants v
    JOIN products p ON p.id = v.product_id
    WHERE p.is_active
),
sales AS (
    SELECT COALESCE(-sum(quantity) FILTER (WHERE created_at >= now() - interval '7 days'), 0)::int   AS units_sold_7d,
           COALESCE(-sum(quantity) FILTER (WHERE created_at >= now() - interval '30 days'), 0)::int  AS units_sold_30d,
           COALESCE(sum(-quantity * unit_price) FILTER (WHERE created_at >= now() - interval '7 days'), 0)::numeric(12,2)  AS revenue_7d,
           COALESCE(sum(-quantity * unit_price) FILTER (WHERE created_at >= now() - interval '30 days'), 0)::numeric(12,2) AS revenue_30d
    FROM stock_movements
    WHERE type IN ('sale', 'return') AND created_at >= now() - interval '30 days'
)
SELECT catalogue.*, sales.* FROM catalogue, sales;

-- name: ReportLowStock :many
-- Colours at or below their reorder level (active products only), most
-- urgent first, with net units sold in the last 30 days for reorder maths.
SELECT s.variant_id, s.product_id, p.name AS product_name, s.colour_name, s.colour_hex,
       s.sku, s.barcode, s.units_left, s.reorder_level,
       COALESCE(recent.units_sold, 0)::int AS units_sold_30d
FROM variant_stock_summary s
JOIN products p ON p.id = s.product_id
LEFT JOIN (
    SELECT variant_id, -sum(quantity) AS units_sold
    FROM stock_movements
    WHERE type IN ('sale', 'return') AND created_at >= now() - interval '30 days'
    GROUP BY variant_id
) recent ON recent.variant_id = s.variant_id
WHERE s.is_low_stock AND p.is_active
ORDER BY (s.units_left::float / GREATEST(s.reorder_level, 1)), s.sku;

-- name: ReportTopSellingColours :many
-- Net units sold (sales minus returns) per colour since @since.
SELECT v.id AS variant_id, v.sku, v.colour_name, v.colour_hex, p.id AS product_id, p.name AS product_name,
       (-sum(m.quantity))::int                        AS units_sold,
       sum(-m.quantity * m.unit_price)::numeric(12,2) AS revenue
FROM stock_movements m
JOIN product_variants v ON v.id = m.variant_id
JOIN products p         ON p.id = v.product_id
WHERE m.type IN ('sale', 'return') AND m.created_at >= @since
GROUP BY v.id, p.id
HAVING -sum(m.quantity) > 0
ORDER BY units_sold DESC, revenue DESC, v.sku
LIMIT @lim;

-- name: ReportTopSellingProducts :many
-- Net units sold (sales minus returns) per design since @since.
SELECT p.id AS product_id, p.name AS product_name,
       (-sum(m.quantity))::int                        AS units_sold,
       sum(-m.quantity * m.unit_price)::numeric(12,2) AS revenue
FROM stock_movements m
JOIN product_variants v ON v.id = m.variant_id
JOIN products p         ON p.id = v.product_id
WHERE m.type IN ('sale', 'return') AND m.created_at >= @since
GROUP BY p.id
HAVING -sum(m.quantity) > 0
ORDER BY units_sold DESC, revenue DESC, p.name
LIMIT @lim;

-- name: ReportDailySales :many
-- Sales-over-time chart: one row per UTC day from @since's day to today,
-- zero-filled. Sales are aggregated once, then joined to the calendar.
WITH daily AS (
    SELECT date_trunc('day', created_at AT TIME ZONE 'UTC') AS day,
           -sum(quantity)               AS units_sold,
           sum(-quantity * unit_price)  AS revenue
    FROM stock_movements
    WHERE type IN ('sale', 'return')
      AND created_at >= date_trunc('day', (sqlc.arg('since')::timestamptz) AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'
    GROUP BY 1
)
SELECT cal.day::date                              AS day,
       COALESCE(daily.units_sold, 0)::int         AS units_sold,
       COALESCE(daily.revenue, 0)::numeric(12,2)  AS revenue
FROM generate_series(date_trunc('day', (sqlc.arg('since')::timestamptz) AT TIME ZONE 'UTC'),
                     date_trunc('day', now() AT TIME ZONE 'UTC'),
                     interval '1 day') AS cal(day)
LEFT JOIN daily ON daily.day = cal.day
ORDER BY cal.day;
