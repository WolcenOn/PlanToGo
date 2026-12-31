-- A separate locality field allows city-wide celebrations without pretending a venue is known.
ALTER TABLE radar_items ADD COLUMN event_municipality TEXT NOT NULL DEFAULT '';
ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_adapter_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_adapter_check CHECK (adapter IN ('feed','agenda','cadiz','madrid','cadiztourism'));
INSERT INTO radar_sources (id,name,feed_url,region,province,kind,adapter,event_topic,enabled) VALUES
 ('cadiz-turismo-eventos','Patronato Provincial de Turismo de Cádiz · Agenda','https://www.cadizturismo.com/es/todos-los-eventos','Andalucía','Cádiz','evento','cadiztourism','',false);
UPDATE radar_items SET event_municipality='Cádiz' WHERE source_id='cadiz-programacion';
UPDATE radar_items SET event_municipality='Madrid' WHERE source_id='madrid-agenda';
