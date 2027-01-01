-- Posting to online markets with the farmer's own accounts (internal/markets/post.go, amazon.go).
CREATE TABLE shop_market_accounts (
  farm_id    TEXT NOT NULL REFERENCES farms(id) ON DELETE CASCADE,
  market     TEXT NOT NULL,
  name       TEXT NOT NULL DEFAULT '',                -- shown to the farmer: @name, or the seller id
  secret     TEXT NOT NULL,                           -- keys and tokens as JSON, encrypted (internal/vault)
  saved_ms   INTEGER NOT NULL,
  expires_ms INTEGER NOT NULL DEFAULT 0,              -- when the connection ends by itself; 0 = it doesn't
  error      TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (farm_id, market)
);
CREATE TABLE shop_photo_door (                        -- the public https address markets fetch photos through
  farm_id TEXT PRIMARY KEY REFERENCES farms(id) ON DELETE CASCADE,
  base    TEXT NOT NULL
);
CREATE TABLE shop_photo_links (                       -- one photo, for a market, for a short while
  token    TEXT PRIMARY KEY,
  photo_id TEXT NOT NULL REFERENCES shop_photos(id) ON DELETE CASCADE,
  until_ms INTEGER NOT NULL
);
CREATE INDEX shop_photo_links_photo ON shop_photo_links(photo_id);
ALTER TABLE shop_market_posts ADD COLUMN remote_state TEXT NOT NULL DEFAULT '';   -- '' | checked | sending | live | failed
ALTER TABLE shop_market_posts ADD COLUMN remote_note TEXT NOT NULL DEFAULT '';    -- what the market said
ALTER TABLE shop_market_posts ADD COLUMN remote_id TEXT NOT NULL DEFAULT '';      -- the post or SKU there
ALTER TABLE shop_market_posts ADD COLUMN remote_draft TEXT NOT NULL DEFAULT '';   -- Instagram: handed over, maybe not shown yet
ALTER TABLE shop_market_posts ADD COLUMN remote_info TEXT NOT NULL DEFAULT '{}';  -- Amazon: product type, questions, answers
ALTER TABLE shop_market_posts ADD COLUMN remote_qty INTEGER NOT NULL DEFAULT 0;   -- how many can be bought there
ALTER TABLE shop_market_posts ADD COLUMN remote_ms INTEGER NOT NULL DEFAULT 0;    -- when it was last looked at
