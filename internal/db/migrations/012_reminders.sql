-- Reminders people write themselves ("replace the queen tomorrow"), on an animal, a flock or fish
-- batch, a hive, a crop plot, a house plant, a compost or fodder store, or the whole farm. A repeating
-- reminder makes its next one when it is marked done, so the done ones stay as a history.

CREATE TABLE reminder_notes (
    id           TEXT PRIMARY KEY,
    farm_id      TEXT NOT NULL REFERENCES farms(id),
    subject_type TEXT NOT NULL DEFAULT 'farm'
                 CHECK (subject_type IN ('farm','animal','batch','hive','plot','houseplant','store')),
    subject_id   TEXT NOT NULL DEFAULT '',
    title        TEXT NOT NULL,
    note         TEXT NOT NULL DEFAULT '',
    due_on       TEXT NOT NULL,                   -- YYYY-MM-DD
    due_time     TEXT NOT NULL DEFAULT '',        -- HH:MM, or empty for "some time that day"
    repeats      TEXT NOT NULL DEFAULT 'none' CHECK (repeats IN ('none','daily','weekly','monthly','yearly','days')),
    repeat_days  INTEGER NOT NULL DEFAULT 0 CHECK (repeat_days >= 0),
    assigned_to  TEXT NOT NULL DEFAULT '',        -- a team member's user id, or empty for anyone
    status       TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','done','cancelled')),
    done_at      TEXT,
    done_by      TEXT NOT NULL DEFAULT '',
    created_by   TEXT NOT NULL,
    created_at   TEXT NOT NULL
);
CREATE INDEX reminder_notes_due ON reminder_notes(farm_id, status, due_on);
CREATE INDEX reminder_notes_subject ON reminder_notes(farm_id, subject_type, subject_id);
