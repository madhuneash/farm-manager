-- House plants: indoor and ornamental plants in a home or nursery, their care log, propagation batches
-- (for multiplying and selling), and plant identification requests.

CREATE TABLE houseplants (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    code        TEXT NOT NULL,                       -- HP-01 ...
    plant_id    TEXT NOT NULL DEFAULT '',            -- catalog id, or '' for a plant not in the catalog
    custom_name TEXT NOT NULL DEFAULT '',
    care        TEXT NOT NULL DEFAULT '',            -- JSON care guide for non-catalog plants (from identification)
    nickname    TEXT NOT NULL DEFAULT '',
    room        TEXT NOT NULL DEFAULT '',
    light       TEXT NOT NULL DEFAULT '' CHECK (light IN ('','low','medium','bright_indirect','direct')),
    pot_cm      REAL NOT NULL DEFAULT 0 CHECK (pot_cm >= 0),
    purpose     TEXT NOT NULL DEFAULT 'home' CHECK (purpose IN ('home','mother','sale')),
    feed        TEXT NOT NULL DEFAULT 'inorganic' CHECK (feed IN ('organic','inorganic')),
    acquired_on TEXT,
    status      TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','gone')),
    notes       TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    UNIQUE (farm_id, code)
);

CREATE TABLE houseplant_logs (
    id            TEXT PRIMARY KEY,
    farm_id       TEXT NOT NULL REFERENCES farms(id),
    houseplant_id TEXT NOT NULL REFERENCES houseplants(id),
    type          TEXT NOT NULL,  -- water, feed, repot, prune, pest, note
    date          TEXT NOT NULL,
    data          TEXT NOT NULL DEFAULT '{}',
    notes         TEXT NOT NULL DEFAULT '',
    created_by    TEXT NOT NULL,
    created_at    TEXT NOT NULL,
    voided_at     TEXT,
    void_reason   TEXT NOT NULL DEFAULT ''
);
CREATE INDEX houseplant_logs_plant ON houseplant_logs(houseplant_id, date);

CREATE TABLE propagations (
    id            TEXT PRIMARY KEY,
    farm_id       TEXT NOT NULL REFERENCES farms(id),
    code          TEXT NOT NULL,                     -- PRP-01 ...
    plant_id      TEXT NOT NULL DEFAULT '',
    custom_name   TEXT NOT NULL DEFAULT '',
    parent_id     TEXT REFERENCES houseplants(id),   -- the mother plant, if it is on record
    method        TEXT NOT NULL DEFAULT '',
    started_on    TEXT NOT NULL,
    started       INTEGER NOT NULL CHECK (started > 0),
    rooted        INTEGER NOT NULL DEFAULT 0 CHECK (rooted >= 0),
    sold          INTEGER NOT NULL DEFAULT 0 CHECK (sold >= 0),
    lost          INTEGER NOT NULL DEFAULT 0 CHECK (lost >= 0),
    kept          INTEGER NOT NULL DEFAULT 0 CHECK (kept >= 0),
    stage         TEXT NOT NULL DEFAULT 'rooting' CHECK (stage IN ('rooting','growing','ready','closed')),
    notes         TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL,
    UNIQUE (farm_id, code)
);

CREATE TABLE plant_ids (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    status      TEXT NOT NULL CHECK (status IN ('pending','done','failed')),
    kind        TEXT NOT NULL CHECK (kind IN ('photo','name')),
    query       TEXT NOT NULL DEFAULT '',            -- the name asked about (photos are not stored)
    result      TEXT NOT NULL DEFAULT '{}',
    error       TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    finished_at TEXT
);
CREATE INDEX plant_ids_farm ON plant_ids(farm_id, created_at);

-- Money can be linked to a house plant or a propagation batch.
CREATE TABLE money_entries_new (
    id                TEXT PRIMARY KEY,
    farm_id           TEXT NOT NULL REFERENCES farms(id),
    kind              TEXT NOT NULL CHECK (kind IN ('setup','running','income')),
    category          TEXT NOT NULL,
    amount_minor      INTEGER NOT NULL CHECK (amount_minor >= 0),
    currency          TEXT NOT NULL,
    date              TEXT NOT NULL,
    description       TEXT NOT NULL DEFAULT '',
    link_type         TEXT NOT NULL CHECK (link_type IN ('animal','batch','location','species','farm','plot','houseplant','propagation')),
    link_id           TEXT NOT NULL DEFAULT '',
    useful_life_years INTEGER,
    source_event_id   TEXT,
    created_by        TEXT NOT NULL,
    created_at        TEXT NOT NULL,
    voided_at         TEXT,
    void_reason       TEXT NOT NULL DEFAULT ''
);
INSERT INTO money_entries_new SELECT id, farm_id, kind, category, amount_minor, currency, date, description, link_type, link_id,
    useful_life_years, source_event_id, created_by, created_at, voided_at, void_reason FROM money_entries;
DROP TABLE money_entries;
ALTER TABLE money_entries_new RENAME TO money_entries;
CREATE INDEX money_farm_date ON money_entries(farm_id, date);
