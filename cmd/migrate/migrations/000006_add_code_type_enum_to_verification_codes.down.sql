-- 1. Drop the composite unique index
DROP INDEX IF EXISTS idx_verification_codes_phone_type;

-- 2. Re-create the basic single-column index
CREATE INDEX IF NOT EXISTS idx_verification_codes_phone ON verification_codes(phone_number);

-- 3. Remove the column from the table
ALTER TABLE verification_codes DROP COLUMN IF EXISTS code_type;

-- 4. Drop the custom ENUM type from the database schema entirely
DROP TYPE IF EXISTS verification_code_type;