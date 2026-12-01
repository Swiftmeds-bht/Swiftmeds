DROP INDEX IF EXISTS analytics_events_pharmacy_idx;
DELETE FROM analytics_events
    WHERE event_type NOT IN ('SEARCH_RECORDED', 'STOCK_UNAVAILABLE');
ALTER TABLE analytics_events DROP COLUMN rating;
ALTER TABLE analytics_events DROP COLUMN hold_id;
ALTER TABLE analytics_events DROP CONSTRAINT analytics_events_event_type_check;
ALTER TABLE analytics_events ADD CONSTRAINT analytics_events_event_type_check
    CHECK (event_type IN ('SEARCH_RECORDED', 'STOCK_UNAVAILABLE'));
