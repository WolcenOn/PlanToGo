UPDATE radar_sources SET enabled=false, adapter='feed' WHERE id IN ('osm-cines-huelva','osm-cines-sevilla');
ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_adapter_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_adapter_check CHECK (adapter IN ('feed','agenda','cadiz','madrid','cadiztourism','clm','catalunya','kulturklik','cinemadirectory','cinemalinks','filmagenda'));
