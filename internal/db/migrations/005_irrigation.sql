-- Irrigation equipment of each plot, so the schedule can give run times. 0 = not known: typical values are used.
ALTER TABLE plots ADD COLUMN emitter_lph   REAL    NOT NULL DEFAULT 0 CHECK (emitter_lph >= 0);    -- drip: one dripper, litres per hour
ALTER TABLE plots ADD COLUMN emitters      INTEGER NOT NULL DEFAULT 0 CHECK (emitters >= 0);       -- drip: drippers on the plot
ALTER TABLE plots ADD COLUMN sprinkler_mmh REAL    NOT NULL DEFAULT 0 CHECK (sprinkler_mmh >= 0);  -- sprinkler: mm of water an hour
