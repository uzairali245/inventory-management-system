-- Per-colour stock picture derived from the ledger:
-- received / sold / left / revenue. "Units sold" is net of returns.
CREATE VIEW variant_stock_summary AS
SELECT
    v.id                                                              AS variant_id,
    v.product_id,
    v.colour_name,
    v.colour_hex,
    v.sku,
    v.barcode,
    COALESCE(v.price_override, p.base_price)                          AS unit_price,
    v.quantity_on_hand                                                AS units_left,
    v.reorder_level,
    v.quantity_on_hand <= v.reorder_level                             AS is_low_stock,
    COALESCE(SUM(m.quantity)  FILTER (WHERE m.type = 'restock'), 0)::int    AS units_received,
    COALESCE(-SUM(m.quantity) FILTER (WHERE m.type = 'sale'), 0)::int       AS units_sold_gross,
    COALESCE(SUM(m.quantity)  FILTER (WHERE m.type = 'return'), 0)::int     AS units_returned,
    COALESCE(-SUM(m.quantity) FILTER (WHERE m.type IN ('sale', 'return')), 0)::int AS units_sold,
    COALESCE(-SUM(m.quantity) FILTER (WHERE m.type = 'damaged'), 0)::int    AS units_damaged,
    COALESCE(SUM(m.quantity)  FILTER (WHERE m.type = 'adjustment'), 0)::int AS units_adjusted,
    COALESCE(SUM(-m.quantity * m.unit_price) FILTER (WHERE m.type IN ('sale', 'return')), 0)::numeric(12,2) AS revenue,
    (v.quantity_on_hand * p.cost_price)::numeric(12,2)                AS stock_value
FROM product_variants v
JOIN products p              ON p.id = v.product_id
LEFT JOIN stock_movements m  ON m.variant_id = v.id
GROUP BY v.id, p.id;
