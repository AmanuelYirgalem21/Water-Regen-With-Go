-- 1. Add the updated_at column
ALTER TABLE verification_codes 
ADD COLUMN updated_at timestamp(0) with time zone NOT NULL DEFAULT NOW();

-- 2. Make phone_number unique
ALTER TABLE verification_codes 
ADD CONSTRAINT unique_verification_codes_phone UNIQUE (phone_number);

-- 3. Clean up the redundant old index (Postgres handles this via the unique constraint now)
DROP INDEX IF EXISTS idx_verification_codes_phone;