-- Notes people write on one thing on the farm: an animal, a flock or fish batch, a hive, a crop plot, a house
-- plant, a compost bed or fodder store, or a feed or other stock item. Unlike reminders they have no day to be
-- done; unlike history entries they can be changed. A removed note is only marked, never shown again.
CREATE TABLE written_notes (
    id           TEXT PRIMARY KEY,
    farm_id      TEXT NOT NULL REFERENCES farms(id),
    subject_type TEXT NOT NULL CHECK (subject_type IN ('animal','batch','hive','plot','houseplant','store','stock')),
    subject_id   TEXT NOT NULL,
    text         TEXT NOT NULL,
    created_by   TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    updated_by   TEXT NOT NULL DEFAULT '',
    updated_at   TEXT NOT NULL DEFAULT '',
    deleted_at   TEXT
);
CREATE INDEX idx_written_notes_subject ON written_notes(farm_id, subject_type, subject_id);
