-- Upgraded homes use the existing approval gate until review is configured.
-- The init use case explicitly sets global all for a newly created home.
CREATE TABLE review_state (
    id INTEGER PRIMARY KEY CHECK (id=1),
    data TEXT NOT NULL CHECK (json_valid(data))
);
INSERT INTO review_state VALUES (1, '{"settings":{"window_days":7,"min_count":20,"min_unchanged_percent":90,"max_rejected":0,"sample_percent":20},"levels":{},"history":[],"ratings":{},"proposals":{}}');
ALTER TABLE checks ADD COLUMN review_json TEXT;
