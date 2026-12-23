-- One animal's own changes to the farm's vaccine list: the same as batch_vaccines (018), for an animal with its own ID.
CREATE TABLE animal_vaccines (
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    animal_id   TEXT NOT NULL REFERENCES animals(id),
    vaccine_id  TEXT NOT NULL,
    enabled     INTEGER,
    data        TEXT NOT NULL DEFAULT '{}',
    updated_by  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    PRIMARY KEY (animal_id, vaccine_id)
);
