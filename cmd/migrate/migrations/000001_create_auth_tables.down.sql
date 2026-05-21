-- 1. Drop Performance Indexes First
DROP INDEX IF EXISTS idx_refresh_tokens_lookup;
DROP INDEX IF EXISTS idx_refresh_tokens_user;
DROP INDEX IF EXISTS idx_social_accounts_user;
DROP INDEX IF EXISTS idx_verification_codes_phone;

-- 2. Drop Dependent Tables First (To avoid violating Foreign Key constraints)
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS user_social_accounts;

-- 3. Drop Base Tables
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS verification_codes;

-- 4. Clean up Custom ENUM Types
DROP TYPE IF EXISTS social_link_type;
DROP TYPE IF EXISTS social_provider;
DROP TYPE IF EXISTS user_status;
DROP TYPE IF EXISTS user_initiated_by;