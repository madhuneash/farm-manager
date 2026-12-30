-- What the agent found a plant is sold as. Each plant is looked up once for a farm, and again only when asked.
CREATE TABLE shop_produce (
  farm_id     TEXT NOT NULL REFERENCES farms(id) ON DELETE CASCADE,
  crop_key    TEXT NOT NULL,
  status      TEXT NOT NULL CHECK (status IN ('looking','done','failed')),
  result      TEXT NOT NULL DEFAULT '',
  error       TEXT NOT NULL DEFAULT '',
  started_at  TEXT NOT NULL,
  finished_at TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (farm_id, crop_key)
);
