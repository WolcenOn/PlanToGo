-- Permanent activities are catalogue records, never synthetic dated events.
ALTER TABLE radar_items DROP CONSTRAINT radar_items_kind_check;
ALTER TABLE radar_items ADD CONSTRAINT radar_items_kind_check CHECK (kind IN ('noticia','convocatoria','normativa','evento','actividad'));
ALTER TABLE radar_items ADD CONSTRAINT radar_activity_no_dates CHECK (kind <> 'actividad' OR (event_start IS NULL AND event_end IS NULL));
ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_region_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_region_check CHECK (region IN ('Andalucía','España','Castilla-La Mancha'));
ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_adapter_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_adapter_check CHECK (adapter IN ('feed','agenda','cadiz','madrid','cadiztourism','clm'));
INSERT INTO radar_sources (id,name,feed_url,region,province,kind,adapter,event_topic) VALUES
 ('clm-albacete','Junta de Comunidades de Castilla-La Mancha · Albacete','https://agendacultural.castillalamancha.es/Albacete','Castilla-La Mancha','Albacete','evento','clm',''),
 ('clm-ciudad-real','Junta de Comunidades de Castilla-La Mancha · Ciudad Real','https://agendacultural.castillalamancha.es/ciudadreal','Castilla-La Mancha','Ciudad Real','evento','clm',''),
 ('clm-cuenca','Junta de Comunidades de Castilla-La Mancha · Cuenca','https://agendacultural.castillalamancha.es/cuenca','Castilla-La Mancha','Cuenca','evento','clm',''),
 ('clm-guadalajara','Junta de Comunidades de Castilla-La Mancha · Guadalajara','https://agendacultural.castillalamancha.es/guadalajara','Castilla-La Mancha','Guadalajara','evento','clm',''),
 ('clm-toledo','Junta de Comunidades de Castilla-La Mancha · Toledo','https://agendacultural.castillalamancha.es/toledo','Castilla-La Mancha','Toledo','evento','clm','');
-- Events still import once; a permanent activity may be planned repeatedly, once per chosen slot.
ALTER TABLE plans ADD COLUMN radar_reusable BOOLEAN NOT NULL DEFAULT false;
DROP INDEX plans_radar_owner_unique;
CREATE UNIQUE INDEX plans_radar_owner_unique ON plans (created_by,radar_item_id) WHERE NOT radar_reusable;
CREATE UNIQUE INDEX plans_radar_activity_slot_unique ON plans (created_by,radar_item_id,confirmed_date) WHERE radar_reusable;
