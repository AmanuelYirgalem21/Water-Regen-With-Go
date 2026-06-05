BEGIN;

-- 1. Remove NOT NULL constraints from husbandry_feeds
ALTER TABLE husbandry_feeds 
    ALTER COLUMN feed_type DROP NOT NULL,
    ALTER COLUMN feed_amount_kg DROP NOT NULL;

-- 2. Remove NOT NULL constraints from husbandry_supplements
ALTER TABLE husbandry_supplements 
    ALTER COLUMN supplement_name DROP NOT NULL,
    ALTER COLUMN supplement_dosage_grams DROP NOT NULL;

COMMIT;