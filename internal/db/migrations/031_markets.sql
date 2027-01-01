-- Selling on other online markets (internal/markets). Only what the shop already shows customers is kept here.
CREATE TABLE shop_market_checks (                     -- what the agent found about a product, once for each name
  farm_id     TEXT NOT NULL REFERENCES farms(id) ON DELETE CASCADE,
  product_key TEXT NOT NULL,
  status      TEXT NOT NULL CHECK (status IN ('looking','done','failed')),
  result      TEXT NOT NULL DEFAULT '',
  error       TEXT NOT NULL DEFAULT '',
  started_at  TEXT NOT NULL,
  finished_at TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (farm_id, product_key)
);
CREATE TABLE shop_market_steps (                      -- the steps of setting up an account the farmer has ticked off
  farm_id TEXT NOT NULL REFERENCES farms(id) ON DELETE CASCADE,
  market  TEXT NOT NULL,
  step    TEXT NOT NULL,
  PRIMARY KEY (farm_id, market, step)
);
CREATE TABLE shop_market_posts (                      -- what is prepared for, or posted on, a market
  listing_id TEXT NOT NULL REFERENCES shop_listings(id) ON DELETE CASCADE,
  farm_id    TEXT NOT NULL,
  market     TEXT NOT NULL,
  status     TEXT NOT NULL CHECK (status IN ('draft','posted','down')),
  title      TEXT NOT NULL,
  body       TEXT NOT NULL,
  details    TEXT NOT NULL DEFAULT '{}',              -- brand, MRP, barcode ...: what only that market asks for
  url        TEXT NOT NULL DEFAULT '',
  writing    TEXT NOT NULL DEFAULT '',                -- when the agent started writing the words; '' = it isn't
  error      TEXT NOT NULL DEFAULT '',
  posted_ms  INTEGER,
  updated_ms INTEGER NOT NULL,
  PRIMARY KEY (listing_id, market)
);
CREATE TABLE shop_picture_ai (                        -- the farmer's own key for a cloud AI that cuts products out of photos
  farm_id       TEXT PRIMARY KEY REFERENCES farms(id) ON DELETE CASCADE,
  provider      TEXT NOT NULL,
  api_key       TEXT NOT NULL,                        -- encrypted (internal/vault)
  monthly_limit INTEGER NOT NULL DEFAULT 50,          -- paid pictures a month; 0 = no limit
  month         TEXT NOT NULL DEFAULT '',
  used          INTEGER NOT NULL DEFAULT 0
);
ALTER TABLE shop_photos ADD COLUMN credit TEXT NOT NULL DEFAULT '';         -- who made it, when it is an openly licensed sample
ALTER TABLE shop_photos ADD COLUMN credit_url TEXT NOT NULL DEFAULT '';
ALTER TABLE shop_photos ADD COLUMN check_status TEXT NOT NULL DEFAULT '';   -- '' | looking | done | failed
ALTER TABLE shop_photos ADD COLUMN check_result TEXT NOT NULL DEFAULT '';
ALTER TABLE shop_photos ADD COLUMN check_started TEXT NOT NULL DEFAULT '';
ALTER TABLE shop_photos ADD COLUMN check_title TEXT NOT NULL DEFAULT '';    -- the product it was checked against
