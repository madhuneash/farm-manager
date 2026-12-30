-- Selling live animals the way the market does: as chicks or young ones, or grown; for meat by live weight, or for breeding by the animal, pair or set.
-- With per_kg, price_minor is for one kg and unit_g is about what one unit weighs. The price is settled when it is weighed.
ALTER TABLE shop_listings ADD COLUMN purpose TEXT NOT NULL DEFAULT '' CHECK (purpose IN ('','meat','breeding'));
ALTER TABLE shop_listings ADD COLUMN stage TEXT NOT NULL DEFAULT '' CHECK (stage IN ('','baby','young','adult'));
ALTER TABLE shop_listings ADD COLUMN per_kg INTEGER NOT NULL DEFAULT 0;
ALTER TABLE shop_listings ADD COLUMN unit_g INTEGER NOT NULL DEFAULT 0;
ALTER TABLE shop_order_items ADD COLUMN purpose TEXT NOT NULL DEFAULT '';
ALTER TABLE shop_order_items ADD COLUMN rate_minor INTEGER NOT NULL DEFAULT 0; -- for a kg; 0 = sold by the unit
ALTER TABLE shop_order_items ADD COLUMN unit_g INTEGER NOT NULL DEFAULT 0;
ALTER TABLE shop_order_items ADD COLUMN weighed_g INTEGER NOT NULL DEFAULT 0;  -- the whole line on the scale; 0 = not weighed
ALTER TABLE shop_orders ADD COLUMN over_refunded_minor INTEGER NOT NULL DEFAULT 0; -- given back because it weighed less
