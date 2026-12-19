-- Apiary: beehives (one colony in one box each), and what is done to them: inspections, honey and wax
-- harvests, feeding, treatments, new queens, splits, swarms and moves to another site.

CREATE TABLE hives (
    id                TEXT PRIMARY KEY,
    farm_id           TEXT NOT NULL REFERENCES farms(id),
    code              TEXT NOT NULL,                         -- HIV-01 ...
    name              TEXT NOT NULL DEFAULT '',
    bee               TEXT NOT NULL DEFAULT 'apis_cerana',   -- catalog bee id
    box_type          TEXT NOT NULL DEFAULT '',
    site              TEXT NOT NULL DEFAULT '',              -- where the box stands (an apiary yard, a field)
    supers            INTEGER NOT NULL DEFAULT 0 CHECK (supers >= 0),   -- honey chambers on top
    frames            INTEGER NOT NULL DEFAULT 0 CHECK (frames >= 0),
    colony_started_on TEXT,                                  -- when this colony was hived: the colony's age
    colony_source     TEXT NOT NULL DEFAULT '',              -- swarm, split, nucleus, package, bought, wild
    parent_id         TEXT,                                  -- the hive it was split from (no FK: synced rows can arrive in any order)
    queen_born_on     TEXT,                                  -- or when the queen was introduced, if her birth isn't known
    queen_source      TEXT NOT NULL DEFAULT '',              -- reared, bought, natural, supersedure, swarm
    queen_mark        TEXT NOT NULL DEFAULT '',              -- paint colour on the queen
    status            TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','queenless','weak','dead','absconded','merged','sold','gone')),
    notes             TEXT NOT NULL DEFAULT '',
    created_at        TEXT NOT NULL,
    UNIQUE (farm_id, code)
);

CREATE TABLE hive_logs (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    hive_id     TEXT NOT NULL REFERENCES hives(id),
    type        TEXT NOT NULL,   -- inspection, harvest, feed, treatment, queen, split, swarm, move, loss, note
    date        TEXT NOT NULL,
    data        TEXT NOT NULL DEFAULT '{}',
    notes       TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    voided_at   TEXT,
    void_reason TEXT NOT NULL DEFAULT ''
);
CREATE INDEX hive_logs_hive ON hive_logs(hive_id, date);

-- Money can be linked to one hive, or to the apiary as a whole (an extractor, bee suits, a honey room).
CREATE TABLE money_entries_new (
    id                TEXT PRIMARY KEY,
    farm_id           TEXT NOT NULL REFERENCES farms(id),
    kind              TEXT NOT NULL CHECK (kind IN ('setup','running','income')),
    category          TEXT NOT NULL,
    amount_minor      INTEGER NOT NULL CHECK (amount_minor >= 0),
    currency          TEXT NOT NULL,
    date              TEXT NOT NULL,
    description       TEXT NOT NULL DEFAULT '',
    link_type         TEXT NOT NULL CHECK (link_type IN ('animal','batch','location','species','farm','plot','houseplant','propagation','hive','apiary')),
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
