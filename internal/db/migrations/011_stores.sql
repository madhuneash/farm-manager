-- Compost and fodder: vermicompost beds and compost heaps, and fodder stores (silage, hay, straw,
-- cut green fodder), with what goes in and comes out of each.

CREATE TABLE stores (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    code        TEXT NOT NULL,                    -- CMP-01 for compost, FOD-01 for fodder
    kind        TEXT NOT NULL,                    -- catalog kind: vermicompost, compost, silage, hay, straw, green_fodder
    name        TEXT NOT NULL DEFAULT '',
    site        TEXT NOT NULL DEFAULT '',
    crop        TEXT NOT NULL DEFAULT '',         -- what it is made from: cow dung and leaves, maize, paddy straw ...
    started_on  TEXT NOT NULL,                    -- filled, sealed or brought in
    ready_on    TEXT,                             -- when it can be used; empty = at once
    input_kg    REAL NOT NULL DEFAULT 0 CHECK (input_kg >= 0),  -- material put in (compost), or fodder made or bought
    worms_kg    REAL NOT NULL DEFAULT 0 CHECK (worms_kg >= 0),
    status      TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','closed')),
    notes       TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    UNIQUE (farm_id, code)
);

CREATE TABLE store_logs (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    store_id    TEXT NOT NULL REFERENCES stores(id),
    type        TEXT NOT NULL,                    -- water, turn, add, harvest, use, sell, spoil, note
    date        TEXT NOT NULL,
    qty_kg      REAL NOT NULL DEFAULT 0 CHECK (qty_kg >= 0),
    data        TEXT NOT NULL DEFAULT '{}',
    notes       TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    voided_at   TEXT,
    void_reason TEXT NOT NULL DEFAULT ''
);
CREATE INDEX store_logs_store ON store_logs(store_id, date);
