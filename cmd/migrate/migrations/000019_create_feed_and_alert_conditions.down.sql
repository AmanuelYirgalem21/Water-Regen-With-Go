BEGIN;

-- Drop the updated indexing optimizations explicitly
DROP INDEX IF EXISTS idx_feed_alert_conditions_type_sensor;
DROP INDEX IF EXISTS idx_feed_alert_conditions_tank_id;

-- Drop the renamed core table structure safely
DROP TABLE IF EXISTS feed_and_alert_conditions;

COMMIT;