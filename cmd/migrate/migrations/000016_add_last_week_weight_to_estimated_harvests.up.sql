BEGIN;

ALTER TABLE estimated_harvests 
ADD COLUMN last_week_shrimp_weight_kg numeric(10,2) NOT NULL CHECK (last_week_shrimp_weight_kg >= 0);

COMMIT;