-- Sync box by box: when two devices change different boxes of one record, both changes are kept.
-- sync_cols remembers when each box of a record last changed and on which device (boxes never changed
-- since the record was made have no row). Triggers keep it current (internal/farmsync).
CREATE TABLE sync_cols (
    tbl     TEXT NOT NULL,
    pk      TEXT NOT NULL,
    col     TEXT NOT NULL,
    version TEXT NOT NULL,
    node    TEXT NOT NULL,
    seq     INTEGER NOT NULL,
    PRIMARY KEY (tbl, pk, col)
) WITHOUT ROWID;

-- Two devices changed the same box before they synced: the newer was kept, and the farmer is told.
CREATE TABLE sync_notices (
    id         TEXT PRIMARY KEY,
    farm_id    TEXT NOT NULL REFERENCES farms(id),
    tbl        TEXT NOT NULL,
    record_id  TEXT NOT NULL,
    name       TEXT NOT NULL DEFAULT '',
    box        TEXT NOT NULL,
    kept       TEXT NOT NULL DEFAULT '',
    lost       TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);
CREATE INDEX sync_notices_farm ON sync_notices(farm_id, created_at);

-- The farm's own clock, so "today" is the farm's day wherever the laptop is. '' = the country's usual one.
ALTER TABLE farms ADD COLUMN timezone TEXT NOT NULL DEFAULT '';
