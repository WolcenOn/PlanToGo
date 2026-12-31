-- Independent municipal sources and an idempotent link from a personal plan to a public event.
ALTER TABLE radar_sources DROP CONSTRAINT radar_sources_adapter_check;
ALTER TABLE radar_sources ADD CONSTRAINT radar_sources_adapter_check CHECK (adapter IN ('feed','agenda','cadiz','madrid'));
INSERT INTO radar_sources (id,name,feed_url,region,province,kind,adapter,event_topic) VALUES
 ('cadiz-programacion','Ayuntamiento de Cádiz · Programación cultural','https://institucional.cadiz.es/programacion_cultural','Andalucía','Cádiz','evento','cadiz',''),
 ('madrid-agenda','Ayuntamiento de Madrid · Datos abiertos (CC BY 4.0)','https://datos.madrid.es/dataset/206974-0-agenda-eventos-culturales-100/resource/206974-4-agenda-eventos-culturales-100-csv/download/206974-4-agenda-eventos-culturales-100-csv.csv','España','Madrid','evento','madrid','');
ALTER TABLE plans ADD COLUMN radar_item_id UUID REFERENCES radar_items(id) ON DELETE SET NULL;
ALTER TABLE plans ADD COLUMN radar_category TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX plans_radar_owner_unique ON plans (created_by, radar_item_id);
