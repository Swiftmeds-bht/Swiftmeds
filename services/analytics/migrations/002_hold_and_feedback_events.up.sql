-- SCRUM-149: count hold and feedback events per pharmacy (GetPharmacyStats).
-- Feedback reuses has_stock for "the patient said it was in stock".
ALTER TABLE analytics_events DROP CONSTRAINT analytics_events_event_type_check;
ALTER TABLE analytics_events ADD CONSTRAINT analytics_events_event_type_check
    CHECK (event_type IN (
        'SEARCH_RECORDED', 'STOCK_UNAVAILABLE',
        'HOLD_REQUESTED', 'HOLD_CONFIRMED', 'HOLD_COLLECTED', 'HOLD_EXPIRED',
        'FEEDBACK_SUBMITTED'));

ALTER TABLE analytics_events ADD COLUMN hold_id TEXT NOT NULL DEFAULT '';
-- 1 to 5, or 0 when no rating was given (and for every non-feedback event).
ALTER TABLE analytics_events ADD COLUMN rating SMALLINT NOT NULL DEFAULT 0
    CHECK (rating BETWEEN 0 AND 5);

CREATE INDEX analytics_events_pharmacy_idx
    ON analytics_events (pharmacy_id, occurred_at)
    WHERE pharmacy_id <> '';
