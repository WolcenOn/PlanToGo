-- Disable new sources and retain saved-plan references during a rollback.
UPDATE radar_sources SET enabled=false, region='España', adapter='feed'
 WHERE id IN ('catalunya-agenda','euskadi-kulturklik');
ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_adapter_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_adapter_check CHECK (adapter IN ('feed','agenda','cadiz','madrid','cadiztourism','clm'));
ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_region_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_region_check CHECK (region IN ('Andalucía','España','Castilla-La Mancha'));
DROP INDEX radar_items_source_quality_idx;
ALTER TABLE radar_items DROP COLUMN withdrawn;
ALTER TABLE radar_sources DROP COLUMN source_updated_at;
