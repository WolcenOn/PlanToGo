DELETE FROM radar_items WHERE source_id='cadiz-turismo-eventos';
DELETE FROM radar_sources WHERE id='cadiz-turismo-eventos';
ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_adapter_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_adapter_check CHECK (adapter IN ('feed','agenda','cadiz','madrid'));
ALTER TABLE radar_items DROP COLUMN event_municipality;
