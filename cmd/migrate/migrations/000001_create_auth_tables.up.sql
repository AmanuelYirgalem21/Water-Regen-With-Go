-- 1. Extensions (Run this first)
CREATE EXTENSION IF NOT EXISTS citext;

-- 2. Create ENUM types
CREATE TYPE user_initiated_by AS ENUM ('normal', 'social');
CREATE TYPE user_status AS ENUM ('pending', 'complete');
CREATE TYPE social_provider AS ENUM ('google', 'apple');
CREATE TYPE social_link_type AS ENUM ('linked', 'created');

-- 3. Create Independent Tables
CREATE TABLE IF NOT EXISTS verification_codes (
    id bigserial PRIMARY KEY,
    phone_number varchar(30) NOT NULL,
    code varchar(10) NOT NULL,
    expires_at timestamp(0) with time zone NOT NULL,
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS users (
    id bigserial PRIMARY KEY,
    phone_number varchar(30) UNIQUE NOT NULL,
    username varchar(255) UNIQUE NOT NULL,
    password bytea NOT NULL, -- Storing hashed password as raw bytes
    initiated_by user_initiated_by NOT NULL DEFAULT 'normal',
    status user_status NOT NULL DEFAULT 'pending',
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),
    updated_at timestamp(0) with time zone NOT NULL DEFAULT NOW()
);

-- 4. Create Dependent Tables (With Foreign Keys linking to users)
CREATE TABLE IF NOT EXISTS user_social_accounts (
    id bigserial PRIMARY KEY,
    user_id bigint NOT NULL,
    social_media social_provider NOT NULL,
    social_media_id varchar(255) NOT NULL,
    type social_link_type NOT NULL DEFAULT 'created',
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),
    updated_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),
    
    CONSTRAINT fk_social_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT uq_user_provider UNIQUE (user_id, social_media)
);

CREATE TABLE IF NOT EXISTS refresh_tokens (
    id bigserial PRIMARY KEY,
    user_id bigint NOT NULL,
    token text UNIQUE NOT NULL,
    expires_at timestamp(0) with time zone NOT NULL,
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),
    updated_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_refresh_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

-- 5. Indexes for Query Performance
CREATE INDEX IF NOT EXISTS idx_verification_codes_phone ON verification_codes(phone_number);
CREATE INDEX IF NOT EXISTS idx_social_accounts_user ON user_social_accounts(user_id);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user ON refresh_tokens(user_id);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_lookup ON refresh_tokens(token);