CREATE TABLE IF NOT EXISTS users (
    id bigserial PRIMARY KEY,
    phone_number varchar(30) UNIQUE NULL, 
    username varchar(255) UNIQUE NULL,        
    password_hash varchar(255) NULL,
    status varchar(50) NOT NULL DEFAULT 'pending',
    user_type varchar(50) NOT NULL DEFAULT 'normal_user',
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),
    updated_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),
    
    -- Strict domain boundary validation constraints
    CONSTRAINT chk_user_status CHECK (status IN ('pending', 'complete')),
    CONSTRAINT chk_user_type CHECK (user_type IN ('normal_user', 'admin'))
);