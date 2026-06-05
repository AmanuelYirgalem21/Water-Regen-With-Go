BEGIN;

-- 1. Drop operational performance optimization indexes first
DROP INDEX IF EXISTS idx_husbandry_supplements_data_id;
DROP INDEX IF EXISTS idx_husbandry_feeds_data_id;
DROP INDEX IF EXISTS idx_husbandry_data_observation_ts;
DROP INDEX IF EXISTS idx_husbandry_data_tank_id;

-- 2. Drop tables in reverse order to respect foreign key dependency hierarchies
DROP TABLE IF EXISTS husbandry_supplements;
DROP TABLE IF EXISTS husbandry_feeds;
DROP TABLE IF EXISTS husbandry_data;

COMMIT;