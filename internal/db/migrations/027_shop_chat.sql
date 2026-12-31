-- What foods contain, looked up once for each product name. A row without food was looked for and not found.
CREATE TABLE shop_foods (
  name       TEXT PRIMARY KEY,
  food       TEXT NOT NULL DEFAULT '',  -- catalog.Food as JSON
  checked_ms INTEGER NOT NULL
);
ALTER TABLE shop_listings ADD COLUMN no_nutrition INTEGER NOT NULL DEFAULT 0;  -- the farmer says the figures don't fit
