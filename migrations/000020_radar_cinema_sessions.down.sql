UPDATE radar_items i SET source_id=s.id FROM radar_sources s
 WHERE i.source_id='agenda-filmoteca' AND s.id='agenda-cine-' || translate(lower(i.event_province),'áéíóúüñ','aeiouun') AND s.enabled;
UPDATE radar_sources SET enabled=false WHERE id='agenda-filmoteca';
UPDATE radar_sources SET enabled=false, adapter='feed' WHERE id='huelva-teatros';
ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_adapter_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_adapter_check CHECK (adapter IN ('feed','agenda','cadiz','madrid','cadiztourism','clm','catalunya','kulturklik','cinemadirectory','cinemalinks','filmagenda','osmcinema'));
