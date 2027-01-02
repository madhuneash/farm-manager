-- A house plant's potting mix, and whether it stands in a cold draught.
ALTER TABLE houseplants ADD COLUMN soil TEXT NOT NULL DEFAULT '';
ALTER TABLE houseplants ADD COLUMN draughty INTEGER NOT NULL DEFAULT 0;
