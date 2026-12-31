DROP INDEX plans_radar_owner_unique;
ALTER TABLE plans DROP COLUMN radar_item_id, DROP COLUMN radar_category;
DELETE FROM radar_sources WHERE id IN ('cadiz-programacion','madrid-agenda');
ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_adapter_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_adapter_check CHECK (adapter IN ('feed','agenda'));
