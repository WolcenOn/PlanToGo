DELETE FROM radar_sources WHERE id LIKE 'agenda-%' AND adapter='agenda';
UPDATE radar_sources SET enabled=true WHERE id='boja-disposiciones';
DROP INDEX radar_items_event_idx;
ALTER TABLE radar_items DROP CONSTRAINT radar_event_date_order, DROP COLUMN schedule, DROP COLUMN venue, DROP COLUMN category, DROP COLUMN event_end, DROP COLUMN event_start;
ALTER TABLE radar_sources DROP COLUMN event_topic, DROP COLUMN adapter;
