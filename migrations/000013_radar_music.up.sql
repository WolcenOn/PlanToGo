-- Public event facts and artist credits, no copied poster files.
ALTER TABLE radar_items
    ADD COLUMN event_province TEXT NOT NULL DEFAULT '',
    ADD COLUMN price_text TEXT NOT NULL DEFAULT '',
    ADD COLUMN poster_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN ticket_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN lineup_text TEXT NOT NULL DEFAULT '',
    ADD COLUMN details_attempted_at TIMESTAMPTZ,
    ADD COLUMN details_checked_at TIMESTAMPTZ;
INSERT INTO radar_sources (id, name, feed_url, region, kind, adapter, event_topic) VALUES
    ('agenda-musica-conciertos', 'Agenda Cultural de Andalucía · Conciertos', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades/conciertos', 'Andalucía', 'evento', 'agenda', 'concierto'),
    ('agenda-musica-festivales', 'Agenda Cultural de Andalucía · Festivales de música', 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades/festivales-de-musica', 'Andalucía', 'evento', 'agenda', 'festival');
