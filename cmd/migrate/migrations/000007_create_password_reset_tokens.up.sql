CREATE TABLE IF NOT EXISTS password_reset_tokens (
    id bigserial PRIMARY KEY,
    token_hash varchar(64) UNIQUE NOT NULL,
    -- PostgreSQL automatically creates a unique index here because of the UNIQUE constraint
    user_id bigint NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    expires_at timestamp(0) with time zone NOT NULL,
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW()
);