ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_adapter_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_adapter_check CHECK (adapter IN ('feed','agenda','cadiz','madrid','cadiztourism','clm','catalunya','kulturklik','cinemadirectory','cinemalinks','filmagenda','osmcinema','huelvateatros'));
INSERT INTO radar_sources (id,name,feed_url,region,province,kind,adapter,event_topic,source_attribution) VALUES
 ('agenda-filmoteca','Filmoteca de Andalucía · Programación','https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades/filmoteca-de-andalucia','Andalucía',NULL,'evento','agenda','cine','Origen de los datos: Filmoteca de Andalucía · AAIICC'),
 ('huelva-teatros','Ayuntamiento de Huelva · Teatros y cine','https://entradas.huelva.es/','Andalucía','Huelva','evento','huelvateatros','espectaculos','Origen de los datos: Ayuntamiento de Huelva')
 ON CONFLICT (id) DO UPDATE SET adapter=EXCLUDED.adapter, enabled=true, source_attribution=EXCLUDED.source_attribution;
