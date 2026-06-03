BEGIN;

-- Re-enforce the strict single-column unique constraint on phone_number
ALTER TABLE verification_codes 
ADD CONSTRAINT unique_verification_codes_phone UNIQUE (phone_number);

COMMIT;