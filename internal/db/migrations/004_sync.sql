-- Sync between devices (a laptop and its phones). Each device keeps a full copy of the farm.
-- sync_rows remembers, for every record, when it last changed and on which device; triggers keep it
-- current (they are made by internal/farmsync at start-up). seq orders the changes on this device.

CREATE TABLE sync_meta (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE sync_rows (
    tbl     TEXT NOT NULL,
    pk      TEXT NOT NULL,                -- JSON array of the primary key values
    farm    TEXT NOT NULL DEFAULT '',     -- the record's farm, so removals can be sent to the right devices
    version TEXT NOT NULL,                -- UTC time of the change, e.g. 2026-12-19T10:15:00.123Z
    node    TEXT NOT NULL,                -- the device that made the change
    deleted INTEGER NOT NULL DEFAULT 0,
    seq     INTEGER NOT NULL,
    PRIMARY KEY (tbl, pk)
);
CREATE INDEX sync_rows_seq ON sync_rows(seq);

-- Holds one row only while a sync writes a record from another device, so the triggers keep that
-- device's time and name instead of stamping the change as new.
CREATE TABLE sync_apply (
    version TEXT NOT NULL,
    node    TEXT NOT NULL
);

-- On the laptop: the phones paired with it.
CREATE TABLE sync_peers (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id),
    name         TEXT NOT NULL DEFAULT '',
    node         TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    created_at   TEXT NOT NULL,
    last_seen_at TEXT
);

-- On a phone: the laptop it is paired with (one at most).
CREATE TABLE sync_link (
    id           INTEGER PRIMARY KEY CHECK (id = 1),
    url          TEXT NOT NULL,
    fingerprint  TEXT NOT NULL,
    token        TEXT NOT NULL,
    hub_node     TEXT NOT NULL,
    user_id      TEXT NOT NULL,
    last_sent    INTEGER NOT NULL DEFAULT 0,  -- this device's changes up to this seq are on the laptop
    last_recv    INTEGER NOT NULL DEFAULT 0,  -- the laptop's changes up to its seq are here
    last_sync_at TEXT,
    last_error   TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL
);
