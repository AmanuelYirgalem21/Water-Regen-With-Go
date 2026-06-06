BEGIN;

DROP INDEX IF EXISTS idx_estimated_harvests_tank_range;

DROP TABLE IF EXISTS estimated_harvests;

COMMIT;