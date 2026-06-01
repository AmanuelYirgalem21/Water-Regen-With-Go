CREATE TABLE IF NOT EXISTS user_oauth_accounts (
    id bigserial PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider varchar(50) NOT NULL,
    provider_user_id varchar(255) NOT NULL,
    linked_during_signup boolean NOT NULL DEFAULT false,
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),

    -- Structural Guardrails: Ensure a provider sub ID is never duplicated across multiple profiles
    CONSTRAINT uq_provider_provider_user_id UNIQUE (provider, provider_user_id),
    
    -- Performance Optimization: Enforce validation criteria constraints on acceptable strings
    CONSTRAINT chk_oauth_provider CHECK (provider IN ('google', 'netflix', 'apple'))
);

-- Optimize routing and join performance queries during callback lookups
CREATE INDEX IF NOT EXISTS idx_user_oauth_accounts_user_id ON user_oauth_accounts(user_id);