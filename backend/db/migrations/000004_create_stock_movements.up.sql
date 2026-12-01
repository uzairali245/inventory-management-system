-- Append-only stock ledger. quantity is signed: + into stock, - out of stock.
-- product_variants.quantity_on_hand is a cache of SUM(quantity), updated in
-- the same transaction as each insert.
CREATE TABLE stock_movements (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    variant_id uuid          NOT NULL REFERENCES product_variants (id) ON DELETE RESTRICT,
    user_id    uuid          REFERENCES users (id) ON DELETE SET NULL,
    type       text          NOT NULL CHECK (type IN ('restock', 'sale', 'return', 'adjustment', 'damaged')),
    quantity   integer       NOT NULL CHECK (quantity <> 0),
    unit_price numeric(10,2) CHECK (unit_price >= 0),
    note       text          NOT NULL DEFAULT '',
    created_at timestamptz   NOT NULL DEFAULT now(),

    -- The sign must match the movement type (adjustments may go either way).
    CONSTRAINT stock_movements_sign_matches_type CHECK (
        (type IN ('restock', 'return') AND quantity > 0) OR
        (type IN ('sale', 'damaged')   AND quantity < 0) OR
        (type = 'adjustment')
    ),
    -- Sales and returns carry the price so revenue is auditable.
    CONSTRAINT stock_movements_price_required CHECK (
        type NOT IN ('sale', 'return') OR unit_price IS NOT NULL
    )
);

CREATE INDEX stock_movements_variant_created_idx ON stock_movements (variant_id, created_at DESC);
CREATE INDEX stock_movements_created_idx         ON stock_movements (created_at DESC);
CREATE INDEX stock_movements_type_created_idx    ON stock_movements (type, created_at DESC);

-- Enforce append-only: corrections are new 'adjustment' rows, never edits.
CREATE OR REPLACE FUNCTION stock_movements_immutable() RETURNS trigger AS $$
BEGIN
    -- Only allowed change: ON DELETE SET NULL when the acting user is deleted.
    IF TG_OP = 'UPDATE'
       AND OLD.user_id IS NOT NULL AND NEW.user_id IS NULL
       AND (NEW.id, NEW.variant_id, NEW.type, NEW.quantity, NEW.unit_price, NEW.note, NEW.created_at)
           IS NOT DISTINCT FROM
           (OLD.id, OLD.variant_id, OLD.type, OLD.quantity, OLD.unit_price, OLD.note, OLD.created_at)
    THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'stock_movements is append-only (% not allowed)', TG_OP
        USING ERRCODE = 'restrict_violation';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER stock_movements_no_update_delete
    BEFORE UPDATE OR DELETE ON stock_movements
    FOR EACH ROW EXECUTE FUNCTION stock_movements_immutable();
