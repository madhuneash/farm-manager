-- The kind of animal a medicine or vaccine is for, so an animal's own page offers only its own. Empty: for any animal.
ALTER TABLE health_products ADD COLUMN species_id TEXT NOT NULL DEFAULT '';
