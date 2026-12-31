-- What the agent found about a farm's crops, such as how the harvest is counted. It syncs, so the phone has it offline.
CREATE TABLE crop_finds (
    id       TEXT PRIMARY KEY,              -- farm id | crop key
    farm_id  TEXT NOT NULL REFERENCES farms(id),
    crop_key TEXT NOT NULL,
    harvest  TEXT NOT NULL DEFAULT '[]',    -- catalog.HarvestUnit list as JSON; empty when nothing was found
    sources  TEXT NOT NULL DEFAULT '[]',
    found_at TEXT NOT NULL
);
CREATE INDEX crop_finds_farm ON crop_finds(farm_id, crop_key);
