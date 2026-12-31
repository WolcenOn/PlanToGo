-- Preserve personal plans; detach reusable links before removing the source/catalogue kind.
UPDATE plans SET radar_item_id=NULL WHERE radar_reusable;
DROP INDEX plans_radar_activity_slot_unique;
DROP INDEX plans_radar_owner_unique;
ALTER TABLE plans DROP COLUMN radar_reusable;
CREATE UNIQUE INDEX plans_radar_owner_unique ON plans (created_by,radar_item_id);
DELETE FROM radar_sources WHERE adapter='clm';
DELETE FROM radar_items WHERE kind='actividad';
ALTER TABLE radar_items DROP CONSTRAINT radar_activity_no_dates;
ALTER TABLE radar_items DROP CONSTRAINT radar_items_kind_check;
ALTER TABLE radar_items ADD CONSTRAINT radar_items_kind_check CHECK (kind IN ('noticia','convocatoria','normativa','evento'));
ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_region_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_region_check CHECK (region IN ('Andalucía','España'));
ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_adapter_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_adapter_check CHECK (adapter IN ('feed','agenda','cadiz','madrid','cadiztourism'));
