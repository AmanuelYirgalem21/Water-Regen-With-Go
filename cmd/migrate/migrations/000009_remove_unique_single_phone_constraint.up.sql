BEGIN;

-- Remove the old constraint blocking a phone number from having multiple code types
ALTER TABLE verification_codes 
DROP CONSTRAINT IF EXISTS unique_verification_codes_phone;

COMMIT;