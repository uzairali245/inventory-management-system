-- Demo data: 2 users, 4 categories, 6 hijab designs × 5–6 colours, and ~6 weeks
-- of stock history (restocks, sales, returns, damage) relative to now().
--
-- Idempotent: safe to run more than once. Stock history is only generated when
-- the ledger is empty.
--
-- Demo logins (development only):
--   admin@example.com / Admin123!   (admin)
--   staff@example.com / Staff123!   (staff)

BEGIN;

-- ---------------------------------------------------------------- users
INSERT INTO users (email, password_hash, name, role) VALUES
    ('admin@example.com', '$2a$12$jUDtKX1LpAgT.a75aAdzfeg9Ime3w8fRkwvhTovg0B4Z50hgA1IJu', 'Demo Admin', 'admin'),
    ('staff@example.com', '$2a$12$xbD.fTwBXJP1hPNF9MSHTOGntpgJO2tJqpXVrxsp3DVc6YGo3ZXbW', 'Demo Staff', 'staff')
ON CONFLICT (email) DO NOTHING;

-- ----------------------------------------------------------- categories
INSERT INTO categories (name) VALUES
    ('Everyday'), ('Occasion'), ('Sport'), ('Underscarf')
ON CONFLICT (name) DO NOTHING;

-- ------------------------------------------------------------- products
INSERT INTO products (name, description, category_id, material, style, length_cm, width_cm, base_price, cost_price)
SELECT d.name, d.description, c.id, d.material, d.style, d.length_cm, d.width_cm, d.base_price, d.cost_price
FROM (VALUES
    ('Premium Chiffon Square',   'Lightweight, semi-sheer chiffon with a soft drape.',      'Everyday',   'chiffon', 'square',     115,  115, 12.99, 4.50),
    ('Everyday Jersey',          'Stretchy, breathable jersey that stays put all day.',      'Everyday',   'jersey',  'rectangle',  180,   70,  9.99, 3.20),
    ('Modal Shawl Luxe',         'Ultra-soft modal blend shawl with a matte finish.',        'Occasion',   'modal',   'shawl',      190,   75, 14.99, 5.80),
    ('Satin Occasion Wrap',      'Silky satin with a subtle sheen for weddings and Eid.',    'Occasion',   'satin',   'rectangle',  180,   70, 24.99, 9.00),
    ('Sport Instant Hijab',      'Slip-on, quick-dry hijab for training and swimming.',      'Sport',      'jersey',  'instant',    NULL, NULL, 11.99, 4.00),
    ('Cotton Tube Underscarf',   'Non-slip cotton tube cap worn under any hijab.',           'Underscarf', 'cotton',  'underscarf', NULL, NULL,  4.99, 1.20)
) AS d(name, description, category, material, style, length_cm, width_cm, base_price, cost_price)
JOIN categories c ON c.name = d.category
WHERE NOT EXISTS (SELECT 1 FROM products p WHERE p.name = d.name);

-- ------------------------------------------------------------- variants
-- initial_stock / restock_every are used only by the history generator below.
CREATE TEMP TABLE seed_variants (
    product_name   text,
    colour_name    text,
    colour_hex     text,
    sku            text,
    barcode        text,
    price_override numeric(10,2),
    reorder_level  int,
    initial_stock  int,
    popularity     numeric  -- daily chance of a sale (0–1)
) ON COMMIT DROP;

INSERT INTO seed_variants VALUES
    -- Premium Chiffon Square
    ('Premium Chiffon Square', 'Dusty Rose',   '#D8A7A7', 'CHF-SQ-DROSE', '5012345000015', NULL,  5, 40, 0.55),
    ('Premium Chiffon Square', 'Black',        '#1C1C1C', 'CHF-SQ-BLACK', '5012345000022', NULL,  8, 60, 0.70),
    ('Premium Chiffon Square', 'Ivory',        '#F4EFE3', 'CHF-SQ-IVORY', '5012345000039', NULL,  5, 30, 0.35),
    ('Premium Chiffon Square', 'Sage Green',   '#A3B18A', 'CHF-SQ-SAGE',  '5012345000046', NULL,  5, 15, 0.45),
    ('Premium Chiffon Square', 'Navy',         '#1F2A44', 'CHF-SQ-NAVY',  '5012345000053', NULL,  5, 35, 0.30),
    ('Premium Chiffon Square', 'Mocha',        '#8B6B5A', 'CHF-SQ-MOCHA', '5012345000060', NULL,  5, 25, 0.40),
    -- Everyday Jersey
    ('Everyday Jersey',        'Black',        '#111111', 'JRS-RC-BLACK', '5012345000077', NULL, 10, 80, 0.80),
    ('Everyday Jersey',        'Charcoal',     '#3B3B3B', 'JRS-RC-CHAR',  '5012345000084', NULL,  8, 50, 0.50),
    ('Everyday Jersey',        'Nude',         '#D9B99B', 'JRS-RC-NUDE',  '5012345000091', NULL,  8, 45, 0.60),
    ('Everyday Jersey',        'Olive',        '#6B6B3A', 'JRS-RC-OLIVE', '5012345000107', NULL,  5, 20, 0.30),
    ('Everyday Jersey',        'Burgundy',     '#6D1A36', 'JRS-RC-BURG',  '5012345000114', NULL,  5, 25, 0.35),
    ('Everyday Jersey',        'Grey Marl',    '#9E9E9E', 'JRS-RC-GREY',  '5012345000121', NULL,  5, 12, 0.40),
    -- Modal Shawl Luxe
    ('Modal Shawl Luxe',       'Taupe',        '#8E7F6F', 'MDL-SH-TAUPE', '5012345000138', NULL,  5, 30, 0.40),
    ('Modal Shawl Luxe',       'Blush',        '#E8C4C4', 'MDL-SH-BLUSH', '5012345000145', NULL,  5, 25, 0.45),
    ('Modal Shawl Luxe',       'Stone',        '#C9C0B1', 'MDL-SH-STONE', '5012345000152', NULL,  5, 20, 0.25),
    ('Modal Shawl Luxe',       'Midnight',     '#191970', 'MDL-SH-MIDNT', '5012345000169', NULL,  5, 20, 0.30),
    ('Modal Shawl Luxe',       'Terracotta',   '#C0634A', 'MDL-SH-TERRA', '5012345000176', 15.99, 4, 10, 0.35),
    ('Modal Shawl Luxe',       'Lilac',        '#C8A2C8', 'MDL-SH-LILAC', '5012345000183', NULL,  5, 18, 0.20),
    -- Satin Occasion Wrap
    ('Satin Occasion Wrap',    'Champagne',    '#E6D3A3', 'STN-RC-CHAMP', '5012345000190', NULL,  3, 15, 0.25),
    ('Satin Occasion Wrap',    'Emerald',      '#046307', 'STN-RC-EMRLD', '5012345000206', 27.99, 3, 12, 0.20),
    ('Satin Occasion Wrap',    'Rose Gold',    '#B76E79', 'STN-RC-RGOLD', '5012345000213', 27.99, 3, 10, 0.30),
    ('Satin Occasion Wrap',    'Silver',       '#C0C0C0', 'STN-RC-SILVR', '5012345000220', NULL,  3, 12, 0.15),
    ('Satin Occasion Wrap',    'Royal Blue',   '#2742A0', 'STN-RC-ROYAL', '5012345000237', NULL,  3,  8, 0.15),
    ('Satin Occasion Wrap',    'Pearl White',  '#F8F6F0', 'STN-RC-PEARL', '5012345000244', NULL,  3, 15, 0.20),
    -- Sport Instant Hijab
    ('Sport Instant Hijab',    'Black',        '#0D0D0D', 'SPT-IN-BLACK', '5012345000251', NULL,  6, 40, 0.50),
    ('Sport Instant Hijab',    'White',        '#FFFFFF', 'SPT-IN-WHITE', '5012345000268', NULL,  5, 25, 0.30),
    ('Sport Instant Hijab',    'Navy',         '#14213D', 'SPT-IN-NAVY',  '5012345000275', NULL,  5, 25, 0.30),
    ('Sport Instant Hijab',    'Teal',         '#1F7A7A', 'SPT-IN-TEAL',  '5012345000282', NULL,  5, 10, 0.25),
    ('Sport Instant Hijab',    'Coral',        '#FF7F6A', 'SPT-IN-CORAL', '5012345000299', NULL,  5, 10, 0.20),
    -- Cotton Tube Underscarf
    ('Cotton Tube Underscarf', 'Black',        '#121212', 'CTN-US-BLACK', '5012345000305', NULL, 15, 100, 0.85),
    ('Cotton Tube Underscarf', 'White',        '#FAFAFA', 'CTN-US-WHITE', '5012345000312', NULL, 10, 60, 0.55),
    ('Cotton Tube Underscarf', 'Nude',         '#D2B48C', 'CTN-US-NUDE',  '5012345000329', NULL, 10, 50, 0.50),
    ('Cotton Tube Underscarf', 'Grey',         '#808080', 'CTN-US-GREY',  '5012345000336', NULL, 10, 30, 0.35),
    ('Cotton Tube Underscarf', 'Navy',         '#1B2A49', 'CTN-US-NAVY',  '5012345000343', NULL, 10, 25, 0.30);

INSERT INTO product_variants (product_id, colour_name, colour_hex, sku, barcode, price_override, reorder_level)
SELECT p.id, s.colour_name, s.colour_hex, s.sku, s.barcode, s.price_override, s.reorder_level
FROM seed_variants s
JOIN products p ON p.name = s.product_name
ON CONFLICT (sku) DO NOTHING;

-- ------------------------------------------------------- stock history
-- Deterministic (setseed) so every fresh database gets the same numbers.
-- For each colour: an initial restock 42 days ago, daily random sales that
-- never oversell, a fortnightly restock for colours running low, the odd return and
-- damaged item. quantity_on_hand is then set from the ledger.
DO $$
DECLARE
    admin_id  uuid := (SELECT id FROM users WHERE email = 'admin@example.com');
    staff_id  uuid := (SELECT id FROM users WHERE email = 'staff@example.com');
    r         record;
    stock     int;
    qty       int;
    day       int;
    ts        timestamptz;
BEGIN
    IF EXISTS (SELECT 1 FROM stock_movements) THEN
        RAISE NOTICE 'stock_movements not empty, skipping history generation';
        RETURN;
    END IF;

    PERFORM setseed(0.42);

    FOR r IN
        SELECT v.id, s.initial_stock, s.popularity, s.reorder_level,
               COALESCE(v.price_override, p.base_price) AS price
        FROM seed_variants s
        JOIN product_variants v ON v.sku = s.sku
        JOIN products p         ON p.id = v.product_id
        ORDER BY s.sku
    LOOP
        stock := r.initial_stock;
        INSERT INTO stock_movements (variant_id, user_id, type, quantity, note, created_at)
        VALUES (r.id, admin_id, 'restock', r.initial_stock, 'Opening stock',
                date_trunc('day', now()) - interval '42 days' + interval '9 hours');

        FOR day IN REVERSE 41..0 LOOP
            ts := date_trunc('day', now()) - make_interval(days => day)
                  + make_interval(hours => 10 + floor(random() * 8)::int, mins => floor(random() * 60)::int);

            -- Fortnightly supplier delivery for colours running low.
            IF day IN (28, 14) AND stock <= r.reorder_level * 2 THEN
                qty := GREATEST(r.initial_stock / 2, 6);
                stock := stock + qty;
                INSERT INTO stock_movements (variant_id, user_id, type, quantity, note, created_at)
                VALUES (r.id, admin_id, 'restock', qty, 'Supplier delivery', ts - interval '2 hours');
            END IF;

            IF random() < r.popularity THEN
                qty := 1 + floor(random() * 2)::int;
                IF stock >= qty THEN
                    stock := stock - qty;
                    INSERT INTO stock_movements (variant_id, user_id, type, quantity, unit_price, created_at)
                    VALUES (r.id, staff_id, 'sale', -qty, r.price, ts);

                    -- About 1 in 25 sales comes back.
                    IF random() < 0.04 AND day > 2 THEN
                        stock := stock + 1;
                        INSERT INTO stock_movements (variant_id, user_id, type, quantity, unit_price, note, created_at)
                        VALUES (r.id, staff_id, 'return', 1, r.price, 'Customer return', ts + interval '2 days');
                    END IF;
                END IF;
            END IF;

            -- Occasional damaged stock.
            IF random() < 0.01 AND stock > 0 THEN
                stock := stock - 1;
                INSERT INTO stock_movements (variant_id, user_id, type, quantity, note, created_at)
                VALUES (r.id, admin_id, 'damaged', -1, 'Snagged in storage', ts + interval '30 minutes');
            END IF;
        END LOOP;
    END LOOP;

    -- Units left is a cache of the ledger.
    UPDATE product_variants v
    SET quantity_on_hand = sub.total
    FROM (SELECT variant_id, SUM(quantity)::int AS total FROM stock_movements GROUP BY variant_id) sub
    WHERE sub.variant_id = v.id;
END $$;

COMMIT;
