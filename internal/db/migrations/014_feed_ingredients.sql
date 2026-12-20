-- What a feed is made of and its analysis, as the seller's page states them.
ALTER TABLE feed_offers ADD COLUMN ingredients TEXT NOT NULL DEFAULT '';
ALTER TABLE feed_offers ADD COLUMN nutrition TEXT NOT NULL DEFAULT '';
-- Rough road distance from the farm to the seller, as the agent estimates it (0 = not known).
ALTER TABLE feed_offers ADD COLUMN distance_km REAL NOT NULL DEFAULT 0;
