-- People who work on the farm, the days they worked and what they were paid. A payment is also a labour cost in
-- money_entries, so it counts once, on the day it was paid.
CREATE TABLE workers (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    name        TEXT NOT NULL,
    phone       TEXT NOT NULL DEFAULT '',
    pay         TEXT NOT NULL DEFAULT 'day' CHECK (pay IN ('day','month')),
    rate_minor  INTEGER NOT NULL DEFAULT 0 CHECK (rate_minor >= 0),
    started_on  TEXT NOT NULL,
    left_on     TEXT NOT NULL DEFAULT '',
    notes       TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL,
    created_at  TEXT NOT NULL
);
CREATE INDEX workers_farm ON workers(farm_id);

-- One row for each worker and day (id = worker:day), so marking the same day on two devices stays one day.
CREATE TABLE work_days (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    worker_id   TEXT NOT NULL REFERENCES workers(id),
    date        TEXT NOT NULL,
    part        REAL NOT NULL CHECK (part >= 0 AND part <= 1),   -- 1 full day, 0.5 half, 0 absent
    extra_minor INTEGER NOT NULL DEFAULT 0 CHECK (extra_minor >= 0),
    rate_minor  INTEGER NOT NULL DEFAULT 0,                      -- the day's rate when it was marked
    note        TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL,
    created_at  TEXT NOT NULL
);
CREATE INDEX work_days_worker ON work_days(worker_id, date);

CREATE TABLE worker_payments (
    id             TEXT PRIMARY KEY,
    farm_id        TEXT NOT NULL REFERENCES farms(id),
    worker_id      TEXT NOT NULL REFERENCES workers(id),
    date           TEXT NOT NULL,
    amount_minor   INTEGER NOT NULL CHECK (amount_minor > 0),
    note           TEXT NOT NULL DEFAULT '',
    money_entry_id TEXT NOT NULL DEFAULT '',
    created_by     TEXT NOT NULL,
    created_at     TEXT NOT NULL,
    voided_at      TEXT
);
CREATE INDEX worker_payments_worker ON worker_payments(worker_id, date);

-- What customers asked for and what they still owe. Money counts as income when it is received.
CREATE TABLE orders (
    id           TEXT PRIMARY KEY,
    farm_id      TEXT NOT NULL REFERENCES farms(id),
    customer     TEXT NOT NULL,
    phone        TEXT NOT NULL DEFAULT '',
    item         TEXT NOT NULL,
    category     TEXT NOT NULL,
    qty          REAL NOT NULL DEFAULT 0 CHECK (qty >= 0),
    unit         TEXT NOT NULL DEFAULT '',
    amount_minor INTEGER NOT NULL CHECK (amount_minor >= 0),
    due_on       TEXT NOT NULL,
    status       TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','delivered','cancelled')),
    delivered_on TEXT NOT NULL DEFAULT '',
    notes        TEXT NOT NULL DEFAULT '',
    created_by   TEXT NOT NULL,
    created_at   TEXT NOT NULL
);
CREATE INDEX orders_farm ON orders(farm_id, status, due_on);

CREATE TABLE order_payments (
    id             TEXT PRIMARY KEY,
    farm_id        TEXT NOT NULL REFERENCES farms(id),
    order_id       TEXT NOT NULL REFERENCES orders(id),
    date           TEXT NOT NULL,
    amount_minor   INTEGER NOT NULL CHECK (amount_minor > 0),
    money_entry_id TEXT NOT NULL DEFAULT '',
    created_by     TEXT NOT NULL,
    created_at     TEXT NOT NULL,
    voided_at      TEXT
);
CREATE INDEX order_payments_order ON order_payments(order_id);

-- Selling prices: what the farmer gets (source 'own') and what the AI helper found, each with its date and source.
CREATE TABLE market_prices (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    item        TEXT NOT NULL,              -- eggs:chicken, milk:cow, live:goat, crop:tomato
    unit        TEXT NOT NULL,
    price_minor INTEGER NOT NULL CHECK (price_minor > 0),
    low_minor   INTEGER NOT NULL DEFAULT 0,
    high_minor  INTEGER NOT NULL DEFAULT 0,
    currency    TEXT NOT NULL,
    market      TEXT NOT NULL DEFAULT '',
    price_on    TEXT NOT NULL,
    source      TEXT NOT NULL CHECK (source IN ('own','web')),
    url         TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    deleted_at  TEXT
);
CREATE INDEX market_prices_item ON market_prices(farm_id, item, price_on);

CREATE TABLE market_runs (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    status      TEXT NOT NULL CHECK (status IN ('running','done','failed')),
    summary     TEXT NOT NULL DEFAULT '',
    error       TEXT NOT NULL DEFAULT '',
    found       INTEGER NOT NULL DEFAULT 0,
    created_by  TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    finished_at TEXT
);
CREATE INDEX market_runs_farm ON market_runs(farm_id, created_at);

-- What grew on a plot before, kept when its crop changes or typed in by the farmer, to plan the next crop.
CREATE TABLE crop_history (
    id         TEXT PRIMARY KEY,
    farm_id    TEXT NOT NULL REFERENCES farms(id),
    plot_id    TEXT NOT NULL REFERENCES plots(id),
    crop_id    TEXT NOT NULL,
    crop_name  TEXT NOT NULL DEFAULT '',
    planted_on TEXT NOT NULL DEFAULT '',
    ended_on   TEXT NOT NULL,
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL,
    deleted_at TEXT
);
CREATE INDEX crop_history_plot ON crop_history(plot_id, ended_on);
