-- Sheds, pens and ponds with their size, what they are for and how the animals are kept, so the farm can tell how many
-- fit. What was spent on one stays in money_entries, linked to the place. A closed place is hidden, not deleted.
ALTER TABLE locations ADD COLUMN species_id TEXT NOT NULL DEFAULT '';
ALTER TABLE locations ADD COLUMN system     TEXT NOT NULL DEFAULT '';
ALTER TABLE locations ADD COLUMN length_m   REAL NOT NULL DEFAULT 0;
ALTER TABLE locations ADD COLUMN width_m    REAL NOT NULL DEFAULT 0;
ALTER TABLE locations ADD COLUMN open_m2    REAL NOT NULL DEFAULT 0;
ALTER TABLE locations ADD COLUMN built_on   TEXT NOT NULL DEFAULT '';
ALTER TABLE locations ADD COLUMN closed_on  TEXT NOT NULL DEFAULT '';

-- Plans for a new farm: what the farmer said (land, animals, prices). The blueprint is worked out from it when shown.
CREATE TABLE farm_plans (
    id         TEXT PRIMARY KEY,
    farm_id    TEXT NOT NULL REFERENCES farms(id),
    name       TEXT NOT NULL,
    input      TEXT NOT NULL,
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    built_at   TEXT NOT NULL DEFAULT '',
    deleted_at TEXT
);
CREATE INDEX idx_farm_plans ON farm_plans(farm_id);

-- Written notes can be on a place too.
CREATE TABLE written_notes_new (
    id           TEXT PRIMARY KEY,
    farm_id      TEXT NOT NULL REFERENCES farms(id),
    subject_type TEXT NOT NULL CHECK (subject_type IN ('animal','batch','hive','plot','houseplant','store','stock','location')),
    subject_id   TEXT NOT NULL,
    text         TEXT NOT NULL,
    created_by   TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    updated_by   TEXT NOT NULL DEFAULT '',
    updated_at   TEXT NOT NULL DEFAULT '',
    deleted_at   TEXT
);
INSERT INTO written_notes_new SELECT id, farm_id, subject_type, subject_id, text, created_by, created_at, updated_by, updated_at, deleted_at FROM written_notes;
DROP TABLE written_notes;
ALTER TABLE written_notes_new RENAME TO written_notes;
CREATE INDEX idx_written_notes_subject ON written_notes(farm_id, subject_type, subject_id);
