BEGIN;

-- 1. Add the user_id column linking directly to your users table
ALTER TABLE tanks 
    ADD COLUMN user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE;

-- 2. Add an index to keep queries fast when filtering tanks by a specific user
CREATE INDEX IF NOT EXISTS idx_tanks_user_id ON tanks(user_id);

COMMIT;