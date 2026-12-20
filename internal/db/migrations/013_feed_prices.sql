-- Feed brands, sellers, prices and customer ratings the weekly check finds near the farm, as suggestions.
CREATE TABLE feed_offers (
    id             TEXT PRIMARY KEY,
    farm_id        TEXT NOT NULL REFERENCES farms(id),
    key            TEXT NOT NULL,                 -- brand + product + pack + seller: the same offer found again updates it
    species        TEXT NOT NULL DEFAULT '[]',    -- JSON list of species ids it is for
    brand          TEXT NOT NULL DEFAULT '',
    product        TEXT NOT NULL,
    kind           TEXT NOT NULL DEFAULT 'complete', -- complete | concentrate | mineral | supplement | fodder | fish | other
    pack           TEXT NOT NULL DEFAULT '',      -- as sold, e.g. "50 kg bag"
    pack_kg        REAL NOT NULL DEFAULT 0,
    price_minor    INTEGER NOT NULL DEFAULT 0,    -- for one pack, in the farm's currency
    prev_price_minor INTEGER NOT NULL DEFAULT 0,  -- the price the check before found
    currency       TEXT NOT NULL DEFAULT '',
    price_seen     INTEGER NOT NULL DEFAULT 0,    -- 1 when the price was found on a cited page
    price_on       TEXT NOT NULL DEFAULT '',
    seller         TEXT NOT NULL DEFAULT '',
    seller_type    TEXT NOT NULL DEFAULT '',      -- local_dealer | cooperative | government | online | brand
    place          TEXT NOT NULL DEFAULT '',
    contact        TEXT NOT NULL DEFAULT '',      -- phone or address the seller lists publicly
    rating         REAL NOT NULL DEFAULT 0,       -- 0–5, 0 when none was shown
    reviews        INTEGER NOT NULL DEFAULT 0,
    review_summary TEXT NOT NULL DEFAULT '',
    why            TEXT NOT NULL DEFAULT '',      -- why it suits these animals
    pick           INTEGER NOT NULL DEFAULT 0,    -- the agent's best choice for its animals
    sources        TEXT NOT NULL DEFAULT '[]',    -- JSON list of {title, url}
    chosen_at      TEXT,                          -- the farmer chose to buy this one
    chosen_by      TEXT NOT NULL DEFAULT '',
    found_at       TEXT NOT NULL,
    updated_at     TEXT NOT NULL,
    seen_at        TEXT NOT NULL,                 -- the last check that found it
    dismissed_at   TEXT,
    UNIQUE (farm_id, key)
);
CREATE INDEX feed_offers_farm ON feed_offers(farm_id, dismissed_at);

-- One weekly (or Check now) look for feed prices.
CREATE TABLE feed_runs (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    started_at  TEXT NOT NULL,
    finished_at TEXT,
    status      TEXT NOT NULL DEFAULT 'running', -- running | done | failed
    summary     TEXT NOT NULL DEFAULT '',
    error       TEXT NOT NULL DEFAULT '',
    started_by  TEXT NOT NULL DEFAULT ''
);
CREATE INDEX feed_runs_farm ON feed_runs(farm_id, started_at);
