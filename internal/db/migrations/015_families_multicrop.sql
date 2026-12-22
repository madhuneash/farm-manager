-- Flocks with parents: the rooster (or drake), the hens, or the breeding flock they were hatched from.
ALTER TABLE batches ADD COLUMN sire_id TEXT;
ALTER TABLE batches ADD COLUMN sire_note TEXT NOT NULL DEFAULT '';
ALTER TABLE batches ADD COLUMN dam_ids TEXT NOT NULL DEFAULT '[]';
ALTER TABLE batches ADD COLUMN parent_batch_id TEXT;
ALTER TABLE batches ADD COLUMN split_from TEXT;

-- What one bag (or other unit) of a feed weighs, so its daily use can be worked out from the animals.
ALTER TABLE stock_items ADD COLUMN kg_per_unit REAL NOT NULL DEFAULT 0;

-- Growth details of a crop that isn't in the built-in guide, as JSON.
ALTER TABLE plots ADD COLUMN crop_info TEXT NOT NULL DEFAULT '';

-- More crops in the same field. The plot's own crop stays on the plot; these grow beside it.
CREATE TABLE plot_crops (
    id         TEXT PRIMARY KEY,
    farm_id    TEXT NOT NULL REFERENCES farms(id),
    plot_id    TEXT NOT NULL REFERENCES plots(id),
    crop_id    TEXT NOT NULL,
    crop_name  TEXT NOT NULL DEFAULT '',
    crop_info  TEXT NOT NULL DEFAULT '',
    variety    TEXT NOT NULL DEFAULT '',
    status     TEXT NOT NULL DEFAULT 'growing',
    planted_on TEXT,
    area_m2    REAL NOT NULL DEFAULT 0,      -- its part of the field; 0 = an even share
    notes      TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);
CREATE INDEX plot_crops_plot ON plot_crops(plot_id);
