BEGIN;

-- 1. Restore NOT NULL constraints to husbandry_feeds
-- WARNING: If there are existing NULL rows in the database, this rollback will fail until you clean or populate them.
ALTER TABLE husbandry_feeds 
    ALTER COLUMN feed_type SET NOT NULL,
    ALTER COLUMN feed_amount_kg SET NOT NULL;

-- 2. Restore NOT NULL constraints to husbandry_supplements
ALTER TABLE husbandry_supplements 
    ALTER COLUMN supplement_name SET NOT NULL,
    ALTER COLUMN supplement_dosage_grams SET NOT NULL;

COMMIT;