CREATE TABLE categories (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       citext      NOT NULL UNIQUE CHECK (length(trim(name)) > 0),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- A product is one hijab design, e.g. "Premium Chiffon Square".
CREATE TABLE products (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name        text          NOT NULL CHECK (length(trim(name)) > 0),
    description text          NOT NULL DEFAULT '',
    category_id uuid          REFERENCES categories (id) ON DELETE SET NULL,
    material    text          NOT NULL CHECK (material IN
                    ('chiffon', 'jersey', 'modal', 'silk', 'cotton', 'crepe', 'satin', 'viscose', 'linen')),
    style       text          NOT NULL CHECK (style IN
                    ('square', 'rectangle', 'instant', 'underscarf', 'khimar', 'shawl')),
    length_cm   integer       CHECK (length_cm > 0),
    width_cm    integer       CHECK (width_cm > 0),
    base_price  numeric(10,2) NOT NULL CHECK (base_price >= 0),
    cost_price  numeric(10,2) NOT NULL DEFAULT 0 CHECK (cost_price >= 0),
    image_url   text,
    is_active   boolean       NOT NULL DEFAULT true,
    created_at  timestamptz   NOT NULL DEFAULT now(),
    updated_at  timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX products_category_id_idx ON products (category_id);
CREATE INDEX products_name_trgm_idx  ON products USING gin (name gin_trgm_ops);

CREATE TRIGGER products_set_updated_at
    BEFORE UPDATE ON products
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- A variant is one colour of a design, with its own SKU, barcode and stock.
CREATE TABLE product_variants (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id       uuid          NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    colour_name      text          NOT NULL CHECK (length(trim(colour_name)) > 0),
    colour_hex       text          NOT NULL CHECK (colour_hex ~ '^#[0-9A-Fa-f]{6}$'),
    sku              text          NOT NULL UNIQUE CHECK (sku ~ '^[A-Z0-9-]{3,64}$'),
    barcode          text          NOT NULL UNIQUE CHECK (barcode ~ '^[0-9A-Za-z]{4,64}$'),
    price_override   numeric(10,2) CHECK (price_override >= 0),
    quantity_on_hand integer       NOT NULL DEFAULT 0 CHECK (quantity_on_hand >= 0), -- "units left"
    reorder_level    integer       NOT NULL DEFAULT 5 CHECK (reorder_level >= 0),
    created_at       timestamptz   NOT NULL DEFAULT now(),
    updated_at       timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (product_id, colour_name)
);

CREATE INDEX product_variants_product_id_idx ON product_variants (product_id);

CREATE TRIGGER product_variants_set_updated_at
    BEFORE UPDATE ON product_variants
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
