-- 1. Re-create the manual index we dropped
CREATE INDEX IF NOT EXISTS idx_verification_codes_phone ON verification_codes(phone_number);

-- 2. Drop the unique constraint
ALTER TABLE verification_codes 
DROP CONSTRAINT IF EXISTS unique_verification_codes_phone;

-- 3. Remove the updated_at column
ALTER TABLE verification_codes 
DROP COLUMN IF EXISTS updated_at;