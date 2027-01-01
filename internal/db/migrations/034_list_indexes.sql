-- Links that lists look records up by, so they stay quick after years of entries.
CREATE INDEX money_link ON money_entries(farm_id, link_type, link_id);
CREATE INDEX money_event ON money_entries(source_event_id);
CREATE INDEX stock_moves_item ON stock_moves(item_id, date);
CREATE INDEX stock_moves_farm ON stock_moves(farm_id, direction, date);
CREATE INDEX stock_moves_money ON stock_moves(money_entry_id);
CREATE INDEX plot_logs_farm ON plot_logs(farm_id, type, date);
CREATE INDEX houseplant_logs_farm ON houseplant_logs(farm_id, type, date);
CREATE INDEX animals_dam ON animals(dam_id);
CREATE INDEX animals_sire ON animals(sire_id);
