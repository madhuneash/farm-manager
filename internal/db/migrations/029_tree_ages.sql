-- Trees and house plants by age. The stage is worked out from the planting date; what is stored here is only the
-- stage the farmer chose instead: sapling | growing | yielding | old, or '' to go by age.
ALTER TABLE plots ADD COLUMN tree_stage TEXT NOT NULL DEFAULT '';
ALTER TABLE plot_crops ADD COLUMN tree_stage TEXT NOT NULL DEFAULT '';
ALTER TABLE houseplants ADD COLUMN planted_on TEXT;                  -- when it was sown, rooted or planted, if known
ALTER TABLE houseplants ADD COLUMN growth TEXT NOT NULL DEFAULT '';
