-- Disease management: vaccination schedules by country and state, outbreak alerts for the farm's area,
-- and warnings when disease seems to be spreading on the farm.

-- When the animals in a batch were born or hatched, so vaccines can follow their age. NULL = the start date.
ALTER TABLE batches ADD COLUMN born_on TEXT;

-- The farm's district (or county), for local outbreak alerts. The state is the farm's region.
ALTER TABLE land ADD COLUMN district TEXT NOT NULL DEFAULT '';

-- The farm's own changes to the built-in schedule: a built-in vaccine turned on or off, or a vaccine of
-- its own (data holds the full entry). Suggested entries came from the local agent and wait for a manager.
CREATE TABLE farm_vaccines (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    vaccine_id  TEXT NOT NULL,
    enabled     INTEGER NOT NULL DEFAULT 1,
    origin      TEXT NOT NULL DEFAULT 'builtin' CHECK (origin IN ('builtin','custom','agent')),
    status      TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','suggested')),
    data        TEXT NOT NULL DEFAULT '{}',
    updated_by  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    UNIQUE (farm_id, vaccine_id)
);

-- Disease alerts: outbreaks reported near the farm (found by the local agent in official sources) and
-- signs of spread on the farm itself.
CREATE TABLE disease_alerts (
    id           TEXT PRIMARY KEY,
    farm_id      TEXT NOT NULL REFERENCES farms(id),
    origin       TEXT NOT NULL CHECK (origin IN ('watch','farm')),
    key          TEXT NOT NULL,                 -- the same outbreak found again updates the alert
    disease      TEXT NOT NULL,
    species      TEXT NOT NULL DEFAULT '[]',    -- JSON list of species ids it affects
    level        TEXT NOT NULL DEFAULT 'warn' CHECK (level IN ('info','warn','alert')),
    place        TEXT NOT NULL DEFAULT '',
    scope        TEXT NOT NULL DEFAULT '',      -- farm | village | district | state | country | neighbouring
    reported_on  TEXT NOT NULL DEFAULT '',
    summary      TEXT NOT NULL DEFAULT '',
    advice       TEXT NOT NULL DEFAULT '',
    sources      TEXT NOT NULL DEFAULT '[]',    -- JSON list of {title, url}
    found_at     TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    dismissed_at TEXT,
    dismissed_by TEXT NOT NULL DEFAULT '',
    UNIQUE (farm_id, key)
);
CREATE INDEX disease_alerts_farm ON disease_alerts(farm_id, dismissed_at);

-- Each check of official sources by the local agent.
CREATE TABLE disease_watch_runs (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    status      TEXT NOT NULL CHECK (status IN ('pending','done','failed')),
    summary     TEXT NOT NULL DEFAULT '',
    checked     TEXT NOT NULL DEFAULT '[]',     -- JSON list of sources the agent looked at
    error       TEXT NOT NULL DEFAULT '',
    started_by  TEXT NOT NULL DEFAULT '',       -- '' = the daily check
    started_at  TEXT NOT NULL,
    finished_at TEXT
);
CREATE INDEX disease_watch_runs_farm ON disease_watch_runs(farm_id, started_at);
