-- Crops and land: the farm's land, its plots (partitions), work logs per plot, and advice from the local agent.

CREATE TABLE land (
    farm_id       TEXT PRIMARY KEY REFERENCES farms(id),
    total_area_m2 REAL NOT NULL DEFAULT 0 CHECK (total_area_m2 >= 0),
    area_unit     TEXT NOT NULL DEFAULT 'acre',   -- how the farm likes to see areas
    latitude      REAL,
    longitude     REAL,
    soil          TEXT NOT NULL DEFAULT '',       -- sandy | loam | clay | ''
    water_source  TEXT NOT NULL DEFAULT '',
    updated_at    TEXT NOT NULL
);

CREATE TABLE plots (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    code        TEXT NOT NULL,                    -- PLT-01 ...
    name        TEXT NOT NULL DEFAULT '',
    area_m2     REAL NOT NULL CHECK (area_m2 > 0),
    crop_id     TEXT NOT NULL DEFAULT '',         -- catalog crop, 'custom', or '' for fallow land
    crop_name   TEXT NOT NULL DEFAULT '',         -- for custom crops
    variety     TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'planned' CHECK (status IN ('planned','growing','harvested','fallow')),
    planted_on  TEXT,
    method      TEXT NOT NULL DEFAULT 'organic' CHECK (method IN ('organic','inorganic','mixed')),
    irrigation  TEXT NOT NULL DEFAULT 'manual' CHECK (irrigation IN ('drip','sprinkler','flood','manual','rainfed')),
    soil        TEXT NOT NULL DEFAULT '',
    notes       TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    UNIQUE (farm_id, code)
);

CREATE TABLE plot_logs (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    plot_id     TEXT NOT NULL REFERENCES plots(id),
    type        TEXT NOT NULL,  -- watering, fertilizer, spray, weeding, sowing, harvest, observation, note
    date        TEXT NOT NULL,
    data        TEXT NOT NULL DEFAULT '{}',
    notes       TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    voided_at   TEXT,
    void_reason TEXT NOT NULL DEFAULT ''
);
CREATE INDEX plot_logs_plot ON plot_logs(plot_id, date);

CREATE TABLE advice (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    plot_id     TEXT NOT NULL REFERENCES plots(id),
    status      TEXT NOT NULL CHECK (status IN ('pending','done','failed')),
    question    TEXT NOT NULL DEFAULT '',
    result      TEXT NOT NULL DEFAULT '{}',
    error       TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    finished_at TEXT
);
CREATE INDEX advice_plot ON advice(plot_id, created_at);

-- Money can now be linked to a plot. SQLite can't change a CHECK, so the table is rebuilt.
CREATE TABLE money_entries_new (
    id                TEXT PRIMARY KEY,
    farm_id           TEXT NOT NULL REFERENCES farms(id),
    kind              TEXT NOT NULL CHECK (kind IN ('setup','running','income')),
    category          TEXT NOT NULL,
    amount_minor      INTEGER NOT NULL CHECK (amount_minor >= 0),
    currency          TEXT NOT NULL,
    date              TEXT NOT NULL,
    description       TEXT NOT NULL DEFAULT '',
    link_type         TEXT NOT NULL CHECK (link_type IN ('animal','batch','location','species','farm','plot')),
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
