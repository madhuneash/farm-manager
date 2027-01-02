-- A sale in the order book or in Money can say what it took from the farm's stock ('eggs:chicken', 'milk:cow',
-- 'crop:<plot>:<further crop>', 'honey:'), so the website stops offering what is already sold. 'none' = nothing.
ALTER TABLE orders ADD COLUMN stock_key TEXT NOT NULL DEFAULT '';
ALTER TABLE money_entries ADD COLUMN stock_key TEXT NOT NULL DEFAULT '';
ALTER TABLE money_entries ADD COLUMN stock_qty REAL NOT NULL DEFAULT 0;
-- A feed can be for several kinds of animal: species_id is the first, these are the others, separated by commas.
ALTER TABLE stock_items ADD COLUMN also_for TEXT NOT NULL DEFAULT '';
-- Refunds say what came back, and each one has a credit note. credit_minor is how much less the order is worth now.
ALTER TABLE shop_order_items ADD COLUMN returned_qty INTEGER NOT NULL DEFAULT 0;
ALTER TABLE shop_order_items ADD COLUMN credit_minor INTEGER NOT NULL DEFAULT 0;
ALTER TABLE shop_orders ADD COLUMN credit_minor INTEGER NOT NULL DEFAULT 0;
UPDATE shop_orders SET credit_minor = MAX(0, refunded_minor - over_refunded_minor);
ALTER TABLE shop_settings ADD COLUMN credit_no INTEGER NOT NULL DEFAULT 0;
CREATE TABLE shop_credit_notes (
    id           TEXT PRIMARY KEY,
    order_id     TEXT NOT NULL REFERENCES shop_orders(id),
    farm_id      TEXT NOT NULL,
    number       TEXT NOT NULL,
    issued_on    TEXT NOT NULL,
    amount_minor INTEGER NOT NULL,
    reason       TEXT NOT NULL DEFAULT '',
    lines        TEXT NOT NULL DEFAULT '[]',         -- JSON: what it is for
    UNIQUE (farm_id, number)
);
CREATE INDEX shop_credit_notes_order ON shop_credit_notes(order_id);
-- Cages one above another: more animals on the same floor.
ALTER TABLE locations ADD COLUMN tiers INTEGER NOT NULL DEFAULT 0;
