ALTER TABLE radar_items ADD COLUMN withdrawn BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE radar_sources ADD COLUMN source_updated_at TIMESTAMPTZ;
ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_region_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_region_check CHECK (region IN ('Andalucía','España','Castilla-La Mancha','Cataluña','País Vasco'));
ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_adapter_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_adapter_check CHECK (adapter IN ('feed','agenda','cadiz','madrid','cadiztourism','clm','catalunya','kulturklik'));
INSERT INTO radar_sources (id,name,feed_url,region,province,kind,adapter,event_topic) VALUES
 ('catalunya-agenda','Generalitat de Catalunya · Departament de Cultura','https://analisi.transparenciacatalunya.cat/resource/rhpv-yr4f.json','Cataluña',NULL,'evento','catalunya',''),
 ('euskadi-kulturklik','Gobierno Vasco · Kulturklik / Open Data Euskadi','https://opendata.euskadi.eus/contenidos/ds_eventos/agenda_cultura_euskadi/es_kultura/adjuntos/kulturklik.json','País Vasco',NULL,'evento','kulturklik','')
 ON CONFLICT (id) DO UPDATE SET enabled=true, region=EXCLUDED.region, adapter=EXCLUDED.adapter;
CREATE INDEX radar_items_source_quality_idx ON radar_items (source_id,last_seen_at) WHERE NOT withdrawn AND kind IN ('evento','actividad');
