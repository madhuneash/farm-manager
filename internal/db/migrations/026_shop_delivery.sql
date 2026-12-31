-- Where a website order goes when that isn't where it is billed, and the paper number of its shipment.
ALTER TABLE shop_orders ADD COLUMN billing TEXT NOT NULL DEFAULT '';  -- an address as JSON; empty = the same as delivery
ALTER TABLE shop_orders ADD COLUMN bill_no TEXT NOT NULL DEFAULT '';
ALTER TABLE shop_addresses ADD COLUMN name TEXT NOT NULL DEFAULT '';  -- who receives it, when not the customer
ALTER TABLE shop_addresses ADD COLUMN phone TEXT NOT NULL DEFAULT '';
ALTER TABLE shop_addresses ADD COLUMN billing TEXT NOT NULL DEFAULT '';
