-- Farm Manager: initial schema.
-- Money is stored as integer minor units (paise, pence, cents) next to an ISO 4217 currency code.
-- Records are voided, never deleted, so history and reports stay complete.

CREATE TABLE users (
    id            TEXT PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE COLLATE NOCASE,
    name          TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    created_at    TEXT NOT NULL
);

CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id),
    expires_at TEXT NOT NULL
);

CREATE TABLE farms (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    country    TEXT NOT NULL,          -- ISO 3166-1 alpha-2
    region     TEXT NOT NULL DEFAULT '',
    currency   TEXT NOT NULL,          -- ISO 4217
    units      TEXT NOT NULL DEFAULT 'metric', -- metric | imperial
    language   TEXT NOT NULL DEFAULT 'en',
    created_at TEXT NOT NULL
);

CREATE TABLE farm_members (
    farm_id TEXT NOT NULL REFERENCES farms(id),
    user_id TEXT NOT NULL REFERENCES users(id),
    role    TEXT NOT NULL CHECK (role IN ('owner','manager','worker')),
    PRIMARY KEY (farm_id, user_id)
);

-- Which catalog species a farm keeps, with per-farm overrides of catalog values.
CREATE TABLE species_configs (
    farm_id    TEXT NOT NULL REFERENCES farms(id),
    species_id TEXT NOT NULL,
    mode       TEXT NOT NULL CHECK (mode IN ('individual','batch')),
    enabled    INTEGER NOT NULL DEFAULT 1,
    overrides  TEXT NOT NULL DEFAULT '{}',  -- JSON, e.g. {"gestation_days": 280}
    PRIMARY KEY (farm_id, species_id)
);

CREATE TABLE locations (
    id         TEXT PRIMARY KEY,
    farm_id    TEXT NOT NULL REFERENCES farms(id),
    code       TEXT NOT NULL,            -- SHD-01, PND-02 ...
    kind       TEXT NOT NULL,            -- shed, pen, pond, tank, cage, incubator, field
    name       TEXT NOT NULL DEFAULT '',
    capacity   INTEGER,
    notes      TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    UNIQUE (farm_id, code)
);

-- Per-farm counters for the numbering system (COW-26-0001, CHK-26-B001, SHD-01).
CREATE TABLE sequences (
    farm_id TEXT NOT NULL,
    seq_key TEXT NOT NULL,
    year    INTEGER NOT NULL,
    next    INTEGER NOT NULL,
    PRIMARY KEY (farm_id, seq_key, year)
);

CREATE TABLE animals (
    id                   TEXT PRIMARY KEY,
    farm_id              TEXT NOT NULL REFERENCES farms(id),
    tag                  TEXT NOT NULL,
    own_tag              TEXT NOT NULL DEFAULT '',
    nickname             TEXT NOT NULL DEFAULT '',
    species_id           TEXT NOT NULL,
    breed                TEXT NOT NULL DEFAULT '',
    sex                  TEXT NOT NULL CHECK (sex IN ('female','male','unknown')),
    dob                  TEXT,
    dob_estimated        INTEGER NOT NULL DEFAULT 0,
    source               TEXT NOT NULL DEFAULT 'purchased', -- purchased, born, promoted, gift
    location_id          TEXT REFERENCES locations(id),
    status               TEXT NOT NULL DEFAULT 'active',
    dam_id               TEXT REFERENCES animals(id),
    sire_id              TEXT REFERENCES animals(id),
    sire_note            TEXT NOT NULL DEFAULT '',          -- AI straw / outside sire
    origin_batch_id      TEXT,
    notes                TEXT NOT NULL DEFAULT '',
    created_at           TEXT NOT NULL,
    UNIQUE (farm_id, tag)
);
CREATE INDEX animals_farm_species ON animals(farm_id, species_id, status);

CREATE TABLE batches (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    tag         TEXT NOT NULL,
    species_id  TEXT NOT NULL,
    name        TEXT NOT NULL DEFAULT '',
    purpose     TEXT NOT NULL DEFAULT '',   -- layer, broiler, breeder, grow_out, sale ...
    stage       TEXT NOT NULL DEFAULT '',
    location_id TEXT REFERENCES locations(id),
    live_count  INTEGER NOT NULL DEFAULT 0,
    start_date  TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'active', -- active | closed
    dam_id      TEXT REFERENCES animals(id),    -- e.g. rabbit litter
    notes       TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    UNIQUE (farm_id, tag)
);
CREATE INDEX batches_farm_species ON batches(farm_id, species_id, status);

-- Append-only log of everything that happens to an animal, batch or location.
CREATE TABLE events (
    id           TEXT PRIMARY KEY,
    farm_id      TEXT NOT NULL REFERENCES farms(id),
    subject_type TEXT NOT NULL CHECK (subject_type IN ('animal','batch','location')),
    subject_id   TEXT NOT NULL,
    type         TEXT NOT NULL,
    date         TEXT NOT NULL,
    data         TEXT NOT NULL DEFAULT '{}',
    created_by   TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    voided_at    TEXT,
    void_reason  TEXT NOT NULL DEFAULT ''
);
CREATE INDEX events_subject ON events(farm_id, subject_type, subject_id, date);
CREATE INDEX events_type ON events(farm_id, type, date);

CREATE TABLE health_products (
    id                   TEXT PRIMARY KEY,
    farm_id              TEXT NOT NULL REFERENCES farms(id),
    name                 TEXT NOT NULL,
    kind                 TEXT NOT NULL, -- medicine, vaccine, dewormer, supplement
    withdrawal_milk_days INTEGER NOT NULL DEFAULT 0,
    withdrawal_meat_days INTEGER NOT NULL DEFAULT 0,
    withdrawal_eggs_days INTEGER NOT NULL DEFAULT 0,
    notes                TEXT NOT NULL DEFAULT ''
);

CREATE TABLE money_entries (
    id                TEXT PRIMARY KEY,
    farm_id           TEXT NOT NULL REFERENCES farms(id),
    kind              TEXT NOT NULL CHECK (kind IN ('setup','running','income')),
    category          TEXT NOT NULL,
    amount_minor      INTEGER NOT NULL CHECK (amount_minor >= 0),
    currency          TEXT NOT NULL,
    date              TEXT NOT NULL,
    description       TEXT NOT NULL DEFAULT '',
    link_type         TEXT NOT NULL CHECK (link_type IN ('animal','batch','location','species','farm')),
    link_id           TEXT NOT NULL DEFAULT '',
    useful_life_years INTEGER,                  -- setup items: for depreciation
    source_event_id   TEXT,                     -- e.g. a sale event
    created_by        TEXT NOT NULL,
    created_at        TEXT NOT NULL,
    voided_at         TEXT,
    void_reason       TEXT NOT NULL DEFAULT ''
);
CREATE INDEX money_farm_date ON money_entries(farm_id, date);

CREATE TABLE stock_items (
    id                 TEXT PRIMARY KEY,
    farm_id            TEXT NOT NULL REFERENCES farms(id),
    name               TEXT NOT NULL,
    kind               TEXT NOT NULL, -- feed, medicine, bedding, other
    unit               TEXT NOT NULL, -- kg, bag, litre, dose
    species_id         TEXT NOT NULL DEFAULT '',
    low_days_threshold INTEGER NOT NULL DEFAULT 7,
    expiry_date        TEXT,
    created_at         TEXT NOT NULL
);

CREATE TABLE stock_moves (
    id             TEXT PRIMARY KEY,
    farm_id        TEXT NOT NULL REFERENCES farms(id),
    item_id        TEXT NOT NULL REFERENCES stock_items(id),
    date           TEXT NOT NULL,
    direction      TEXT NOT NULL CHECK (direction IN ('in','out')),
    qty            REAL NOT NULL CHECK (qty > 0),
    money_entry_id TEXT,
    link_type      TEXT NOT NULL DEFAULT 'farm',
    link_id        TEXT NOT NULL DEFAULT '',
    note           TEXT NOT NULL DEFAULT '',
    created_by     TEXT NOT NULL,
    created_at     TEXT NOT NULL
);

CREATE TABLE water_logs (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    location_id TEXT NOT NULL REFERENCES locations(id),
    date        TEXT NOT NULL,
    temp_c      REAL,
    ph          REAL,
    do_mg_l     REAL,
    ammonia     REAL,
    nitrite     REAL,
    notes       TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL,
    created_at  TEXT NOT NULL
);

-- Hardware (later phase): devices and their readings.
CREATE TABLE devices (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    kind        TEXT NOT NULL, -- water_sensor, rfid_reader, scale, incubator, feeder
    name        TEXT NOT NULL,
    location_id TEXT REFERENCES locations(id),
    created_at  TEXT NOT NULL
);

CREATE TABLE sensor_readings (
    device_id TEXT NOT NULL REFERENCES devices(id),
    at        TEXT NOT NULL,
    metric    TEXT NOT NULL,
    value     REAL NOT NULL
);

CREATE TABLE audit_log (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    farm_id   TEXT NOT NULL,
    user_id   TEXT NOT NULL,
    action    TEXT NOT NULL,
    entity    TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    detail    TEXT NOT NULL DEFAULT '',
    at        TEXT NOT NULL
);
CREATE INDEX audit_farm ON audit_log(farm_id, at);
