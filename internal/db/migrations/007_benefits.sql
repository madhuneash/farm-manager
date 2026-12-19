-- Free vaccination camps, government schemes, subsidies and similar help the nightly check finds near the farm.
CREATE TABLE farm_benefits (
    id           TEXT PRIMARY KEY,
    farm_id      TEXT NOT NULL REFERENCES farms(id),
    key          TEXT NOT NULL,                 -- the same scheme found again updates it
    title        TEXT NOT NULL,
    kind         TEXT NOT NULL DEFAULT 'other', -- vaccination_camp | health_camp | scheme | subsidy | insurance | loan | training | input_supply | other
    species      TEXT NOT NULL DEFAULT '[]',    -- JSON list of species ids it is for
    crops        TEXT NOT NULL DEFAULT '[]',    -- JSON list of crop names it is for
    place        TEXT NOT NULL DEFAULT '',
    scope        TEXT NOT NULL DEFAULT '',      -- village | district | state | country
    starts_on    TEXT NOT NULL DEFAULT '',
    ends_on      TEXT NOT NULL DEFAULT '',
    deadline     TEXT NOT NULL DEFAULT '',      -- last day to apply or register
    reported_on  TEXT NOT NULL DEFAULT '',
    summary      TEXT NOT NULL DEFAULT '',
    how_to       TEXT NOT NULL DEFAULT '',      -- where to go, what to bring, whom to call
    sources      TEXT NOT NULL DEFAULT '[]',    -- JSON list of {title, url}
    found_at     TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    dismissed_at TEXT,
    dismissed_by TEXT NOT NULL DEFAULT '',
    UNIQUE (farm_id, key)
);
CREATE INDEX farm_benefits_farm ON farm_benefits(farm_id, dismissed_at);

-- What the nightly check found about schemes and camps (the disease part keeps using summary).
ALTER TABLE disease_watch_runs ADD COLUMN benefits_summary TEXT NOT NULL DEFAULT '';
ALTER TABLE disease_watch_runs ADD COLUMN benefits_error TEXT NOT NULL DEFAULT '';
