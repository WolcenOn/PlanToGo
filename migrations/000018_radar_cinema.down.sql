UPDATE radar_sources SET enabled=false, adapter='feed' WHERE id IN ('agenda-cines-andalucia','cines-enlaces-oficiales','filmagenda-sesiones');
ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_adapter_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_adapter_check CHECK (adapter IN ('feed','agenda','cadiz','madrid','cadiztourism','clm','catalunya','kulturklik'));
DROP INDEX radar_items_showtime_idx;
ALTER TABLE radar_items DROP COLUMN website_url, DROP COLUMN event_showtime;
ALTER TABLE radar_sources DROP COLUMN source_attribution;
