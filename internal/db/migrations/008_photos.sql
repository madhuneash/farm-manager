-- Photos of animals, flocks and batches, and house plants, to help tell them apart. Small JPEGs (the apps
-- shrink them before upload), kept as base64 text so they sync between the laptop and phones like any record.
-- No unique key per subject: two devices may each add one while apart; the newest is shown first.
CREATE TABLE photos (
    id           TEXT PRIMARY KEY,
    farm_id      TEXT NOT NULL REFERENCES farms(id),
    subject_type TEXT NOT NULL,              -- animal | batch | houseplant
    subject_id   TEXT NOT NULL,
    mime         TEXT NOT NULL DEFAULT 'image/jpeg',
    data         TEXT NOT NULL,              -- base64
    taken_on     TEXT NOT NULL,              -- YYYY-MM-DD
    created_by   TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL
);
CREATE INDEX photos_subject ON photos(farm_id, subject_type, subject_id, created_at);
