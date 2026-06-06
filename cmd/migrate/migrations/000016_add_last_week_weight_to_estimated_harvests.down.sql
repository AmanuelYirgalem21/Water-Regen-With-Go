BEGIN;

ALTER TABLE estimated_harvests 
DROP COLUMN IF EXISTS last_week_shrimp_weight_kg;

COMMIT;