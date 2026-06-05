BEGIN;

-- 1. Create a separate sequence for generating sequential tank codes
CREATE SEQUENCE IF NOT EXISTS tank_code_seq START WITH 1;

-- 2. Modify the tanks table to add the auto-generating zero-padded sequential code (e.g., T0000001)
ALTER TABLE tanks 
    ADD COLUMN tank_code varchar(20) UNIQUE NOT NULL DEFAULT 'T' || lpad(nextval('tank_code_seq')::text, 7, '0');

-- 3. Rename columns to include descriptive measurement units (Using PPT for shrimp aquaculture safety)
ALTER TABLE tanks RENAME COLUMN avg_body_weight_at_stocking TO avg_body_weight_at_stocking_grams;
ALTER TABLE tanks RENAME COLUMN salinity TO salinity_percentage;
ALTER TABLE tanks RENAME COLUMN number_stocked TO number_stocked_pcs;

-- 4. Strip out water parameter metrics columns migrating to the husbandry logs domain
ALTER TABLE tanks
    DROP COLUMN IF EXISTS water_temperature,
    DROP COLUMN IF EXISTS dissolved_oxygen,
    DROP COLUMN IF EXISTS ph,
    DROP COLUMN IF EXISTS nh4_ammonia,
    DROP COLUMN IF EXISTS no2_nitrite,
    DROP COLUMN IF EXISTS alkalinity;

COMMIT;