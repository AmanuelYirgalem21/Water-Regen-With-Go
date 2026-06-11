BEGIN;

-- Drop the condition matrix optimization indices explicitly
DROP INDEX IF EXISTS idx_feed_increase_conditions_start_hour;
DROP INDEX IF EXISTS idx_feed_increase_conditions_tank_id;

-- Drop the core structural tracking table safely
DROP TABLE IF EXISTS feed_increase_conditions;

COMMIT;