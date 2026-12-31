DELETE FROM radar_items WHERE source_id IN ('agenda-musica-conciertos','agenda-musica-festivales');
DELETE FROM radar_sources WHERE id IN ('agenda-musica-conciertos','agenda-musica-festivales');
ALTER TABLE radar_items DROP COLUMN event_province, DROP COLUMN price_text, DROP COLUMN poster_url,
    DROP COLUMN ticket_url, DROP COLUMN lineup_text, DROP COLUMN details_attempted_at, DROP COLUMN details_checked_at;
