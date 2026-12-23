-- One batch's own changes to the farm's vaccine list, so batches of different ages can follow different schedules.
-- A vaccine with no row here follows the farm's list. enabled NULL: on or off as the farm's; data '{}': the farm's ages.
-- A vaccine only this batch gets has its full entry in data and no counterpart in farm_vaccines.
CREATE TABLE batch_vaccines (
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    batch_id    TEXT NOT NULL REFERENCES batches(id),
    vaccine_id  TEXT NOT NULL,
    enabled     INTEGER,
    data        TEXT NOT NULL DEFAULT '{}',
    updated_by  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    PRIMARY KEY (batch_id, vaccine_id)
);
