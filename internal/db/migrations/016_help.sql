-- Questions about a sick animal, a pest or a crop disease, with the answer kept on the record it is about:
-- one animal, a flock or fish batch, every animal of a kind, a crop plot, all crops, a hive or a house plant.
-- The photos sent with a question are in the photos table, with subject_type 'help'.

CREATE TABLE help_requests (
    id           TEXT PRIMARY KEY,
    farm_id      TEXT NOT NULL REFERENCES farms(id),
    subject_type TEXT NOT NULL CHECK (subject_type IN ('animal','batch','species','plot','crops','hive','houseplant')),
    subject_id   TEXT NOT NULL DEFAULT '',        -- the species id for 'species', empty for 'crops'
    label        TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL CHECK (status IN ('pending','done','failed')),
    question     TEXT NOT NULL DEFAULT '',
    result       TEXT NOT NULL DEFAULT '{}',
    error        TEXT NOT NULL DEFAULT '',
    created_by   TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    finished_at  TEXT
);
CREATE INDEX help_subject ON help_requests(farm_id, subject_type, subject_id, created_at);
