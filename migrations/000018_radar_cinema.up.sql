ALTER TABLE radar_items ADD COLUMN website_url TEXT NOT NULL DEFAULT '', ADD COLUMN event_showtime TIMESTAMPTZ;
ALTER TABLE radar_sources ADD COLUMN source_attribution TEXT NOT NULL DEFAULT '';
ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_adapter_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_adapter_check CHECK (adapter IN ('feed','agenda','cadiz','madrid','cadiztourism','clm','catalunya','kulturklik','cinemadirectory','cinemalinks','filmagenda'));
INSERT INTO radar_sources (id,name,feed_url,region,province,kind,adapter,event_topic) VALUES
 ('agenda-cines-andalucia','Junta de Andalucía · Directorio de cines','https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/espacios/cines','Andalucía',NULL,'evento','cinemadirectory','cine'),
 ('cines-enlaces-oficiales','PlanToGo · enlaces oficiales de salas','https://www.compraentradas.com/Cines','España',NULL,'evento','cinemalinks','cine'),
 ('filmagenda-sesiones','FilmAgenda · Sesiones publicadas','https://data.filmagenda.es/v1/current.json','España',NULL,'evento','filmagenda','cine')
 ON CONFLICT (id) DO UPDATE SET enabled=true, region=EXCLUDED.region, adapter=EXCLUDED.adapter, event_topic=EXCLUDED.event_topic;
CREATE INDEX radar_items_showtime_idx ON radar_items (event_showtime) WHERE event_showtime IS NOT NULL AND NOT withdrawn;
