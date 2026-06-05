BEGIN;

-- 2. Revert descriptive suffix column names back to original states exactly matching version 000010
ALTER TABLE tanks RENAME COLUMN avg_body_weight_at_stocking_grams TO avg_body_weight_at_stocking;
ALTER TABLE tanks RENAME COLUMN salinity_percentage TO salinity;
ALTER TABLE tanks RENAME COLUMN number_stocked_pcs TO number_stocked;

-- 2. Restore the original un-suffixed columns back onto the tanks schema block
ALTER TABLE tanks
    ADD COLUMN water_temperature numeric(6,2),
    ADD COLUMN dissolved_oxygen numeric(6,2),
    ADD COLUMN ph numeric(6,2),
    ADD COLUMN nh4_ammonia numeric(6,2),
    ADD COLUMN no2_nitrite numeric(6,2),
    ADD COLUMN alkalinity numeric(6,2);


-- 3. Strip out the sequential tank code architecture additions safely
ALTER TABLE tanks DROP COLUMN IF EXISTS tank_code;
DROP SEQUENCE IF EXISTS tank_code_seq;

COMMIT;