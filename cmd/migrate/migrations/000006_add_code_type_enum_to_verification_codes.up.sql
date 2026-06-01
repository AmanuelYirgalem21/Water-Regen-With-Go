-- 1. Create the custom ENUM type
CREATE TYPE verification_code_type AS ENUM ('register', 'reset');

-- 2. Add the code_type column to the table allowing NULL temporarily
ALTER TABLE verification_codes ADD COLUMN code_type verification_code_type;

-- 3. Backfill any existing database rows to a default 'register' state
UPDATE verification_codes SET code_type = 'register' WHERE code_type IS NULL;

-- 4. Enforce the NOT NULL constraint now that everything is backfilled
ALTER TABLE verification_codes ALTER COLUMN code_type SET NOT NULL;

-- 5. Drop the legacy basic index
DROP INDEX IF EXISTS idx_verification_codes_phone;

-- 6. Create a Composite Unique Index tracking BOTH phone and type together
CREATE UNIQUE INDEX IF NOT EXISTS idx_verification_codes_phone_type 
ON verification_codes(phone_number, code_type);