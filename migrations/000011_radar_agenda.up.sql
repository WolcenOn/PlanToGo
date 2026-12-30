-- Separate date-bearing plans from articles and official publications.
ALTER TABLE radar_sources ADD COLUMN adapter TEXT NOT NULL DEFAULT 'feed' CHECK (adapter IN ('feed', 'agenda'));
ALTER TABLE radar_sources ADD COLUMN event_topic TEXT NOT NULL DEFAULT '';
ALTER TABLE radar_items ADD COLUMN event_start DATE;
ALTER TABLE radar_items ADD COLUMN event_end DATE;
ALTER TABLE radar_items ADD COLUMN category TEXT NOT NULL DEFAULT '';
ALTER TABLE radar_items ADD COLUMN venue TEXT NOT NULL DEFAULT '';
ALTER TABLE radar_items ADD COLUMN schedule TEXT NOT NULL DEFAULT '';
ALTER TABLE radar_items ADD CONSTRAINT radar_event_date_order CHECK (event_end IS NULL OR (event_start IS NOT NULL AND event_end >= event_start));
CREATE INDEX radar_items_event_idx ON radar_items (event_start, event_end, category) WHERE kind='evento';

-- Keep historical records; exclude the overly broad BOJA channel from display and collection.
UPDATE radar_sources SET enabled=false WHERE id='boja-disposiciones';

INSERT INTO radar_sources (id, name, feed_url, region, province, kind, adapter, event_topic) VALUES
    ('agenda-cine-almeria', 'Agenda Cultural de Andalucía · Cine · Almería', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1438&topic=1433', 'Andalucía', 'Almería', 'evento', 'agenda', 'cine'),
    ('agenda-cine-cadiz', 'Agenda Cultural de Andalucía · Cine · Cádiz', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1439&topic=1433', 'Andalucía', 'Cádiz', 'evento', 'agenda', 'cine'),
    ('agenda-cine-cordoba', 'Agenda Cultural de Andalucía · Cine · Córdoba', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1440&topic=1433', 'Andalucía', 'Córdoba', 'evento', 'agenda', 'cine'),
    ('agenda-cine-granada', 'Agenda Cultural de Andalucía · Cine · Granada', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1485&topic=1433', 'Andalucía', 'Granada', 'evento', 'agenda', 'cine'),
    ('agenda-cine-huelva', 'Agenda Cultural de Andalucía · Cine · Huelva', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1442&topic=1433', 'Andalucía', 'Huelva', 'evento', 'agenda', 'cine'),
    ('agenda-cine-jaen', 'Agenda Cultural de Andalucía · Cine · Jaén', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1489&topic=1433', 'Andalucía', 'Jaén', 'evento', 'agenda', 'cine'),
    ('agenda-cine-malaga', 'Agenda Cultural de Andalucía · Cine · Málaga', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1444&topic=1433', 'Andalucía', 'Málaga', 'evento', 'agenda', 'cine'),
    ('agenda-cine-sevilla', 'Agenda Cultural de Andalucía · Cine · Sevilla', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1445&topic=1433', 'Andalucía', 'Sevilla', 'evento', 'agenda', 'cine'),
    ('agenda-espectaculos-almeria', 'Agenda Cultural de Andalucía · Espectáculos · Almería', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1438&topic=1429', 'Andalucía', 'Almería', 'evento', 'agenda', 'espectaculos'),
    ('agenda-espectaculos-cadiz', 'Agenda Cultural de Andalucía · Espectáculos · Cádiz', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1439&topic=1429', 'Andalucía', 'Cádiz', 'evento', 'agenda', 'espectaculos'),
    ('agenda-espectaculos-cordoba', 'Agenda Cultural de Andalucía · Espectáculos · Córdoba', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1440&topic=1429', 'Andalucía', 'Córdoba', 'evento', 'agenda', 'espectaculos'),
    ('agenda-espectaculos-granada', 'Agenda Cultural de Andalucía · Espectáculos · Granada', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1485&topic=1429', 'Andalucía', 'Granada', 'evento', 'agenda', 'espectaculos'),
    ('agenda-espectaculos-huelva', 'Agenda Cultural de Andalucía · Espectáculos · Huelva', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1442&topic=1429', 'Andalucía', 'Huelva', 'evento', 'agenda', 'espectaculos'),
    ('agenda-espectaculos-jaen', 'Agenda Cultural de Andalucía · Espectáculos · Jaén', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1489&topic=1429', 'Andalucía', 'Jaén', 'evento', 'agenda', 'espectaculos'),
    ('agenda-espectaculos-malaga', 'Agenda Cultural de Andalucía · Espectáculos · Málaga', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1444&topic=1429', 'Andalucía', 'Málaga', 'evento', 'agenda', 'espectaculos'),
    ('agenda-espectaculos-sevilla', 'Agenda Cultural de Andalucía · Espectáculos · Sevilla', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1445&topic=1429', 'Andalucía', 'Sevilla', 'evento', 'agenda', 'espectaculos'),
    ('agenda-flamenco-almeria', 'Agenda Cultural de Andalucía · Flamenco · Almería', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1438&topic=1437', 'Andalucía', 'Almería', 'evento', 'agenda', 'flamenco'),
    ('agenda-flamenco-cadiz', 'Agenda Cultural de Andalucía · Flamenco · Cádiz', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1439&topic=1437', 'Andalucía', 'Cádiz', 'evento', 'agenda', 'flamenco'),
    ('agenda-flamenco-cordoba', 'Agenda Cultural de Andalucía · Flamenco · Córdoba', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1440&topic=1437', 'Andalucía', 'Córdoba', 'evento', 'agenda', 'flamenco'),
    ('agenda-flamenco-granada', 'Agenda Cultural de Andalucía · Flamenco · Granada', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1485&topic=1437', 'Andalucía', 'Granada', 'evento', 'agenda', 'flamenco'),
    ('agenda-flamenco-huelva', 'Agenda Cultural de Andalucía · Flamenco · Huelva', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1442&topic=1437', 'Andalucía', 'Huelva', 'evento', 'agenda', 'flamenco'),
    ('agenda-flamenco-jaen', 'Agenda Cultural de Andalucía · Flamenco · Jaén', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1489&topic=1437', 'Andalucía', 'Jaén', 'evento', 'agenda', 'flamenco'),
    ('agenda-flamenco-malaga', 'Agenda Cultural de Andalucía · Flamenco · Málaga', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1444&topic=1437', 'Andalucía', 'Málaga', 'evento', 'agenda', 'flamenco'),
    ('agenda-flamenco-sevilla', 'Agenda Cultural de Andalucía · Flamenco · Sevilla', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1445&topic=1437', 'Andalucía', 'Sevilla', 'evento', 'agenda', 'flamenco');
