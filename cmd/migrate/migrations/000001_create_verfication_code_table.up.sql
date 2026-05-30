CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE IF NOT EXISTS verification_codes (
    id bigserial PRIMARY KEY,
    phone_number varchar(30) NOT NULL,
    code varchar(10) NOT NULL,
    expires_at timestamp(0) with time zone NOT NULL,
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW()
);

-- Speeds up lookups when verifying the user's input
CREATE INDEX IF NOT EXISTS idx_verification_codes_phone ON verification_codes(phone_number);