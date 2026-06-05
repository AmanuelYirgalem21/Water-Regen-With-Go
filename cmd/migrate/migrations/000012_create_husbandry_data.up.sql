BEGIN;

-- 1. Create the Core Husbandry Checkpoints Table
CREATE TABLE IF NOT EXISTS husbandry_data (
    id bigserial PRIMARY KEY,
    tank_id bigint NOT NULL REFERENCES tanks(id) ON DELETE CASCADE,
    
    -- Descriptive timestamp tracking name (Enforces present or past boundary rules)
    observation_timestamp timestamp(0) with time zone NOT NULL CHECK (observation_timestamp <= NOW()),
    
    -- Descriptive Water Parameter Metrics
    water_temperature_celsius numeric(6,2),
    dissolved_oxygen_mg_per_l numeric(6,2),
    ph_value numeric(6,2),
    nh4_ammonia_mg_per_l numeric(6,2),
    no2_nitrite_mg_per_l numeric(6,2),
    alkalinity_mg_per_l numeric(6,2),
    
    -- Descriptive Operational Parameters
    is_cleaned boolean NOT NULL DEFAULT false,
    
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),
    updated_at timestamp(0) with time zone NOT NULL DEFAULT NOW()
);

-- 2. Create Child Table to support 0 to MANY Feeds per Checkpoint row
CREATE TABLE IF NOT EXISTS husbandry_feeds (
    id bigserial PRIMARY KEY,
    husbandry_data_id bigint NOT NULL REFERENCES husbandry_data(id) ON DELETE CASCADE,
    
    feed_type varchar(30) NOT NULL,
    feed_amount_kg numeric(10,2) NOT NULL CHECK (feed_amount_kg >= 0),
    
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW()
);

-- 3. Create Child Table to support 0 to MANY Supplements per Checkpoint row
CREATE TABLE IF NOT EXISTS husbandry_supplements (
    id bigserial PRIMARY KEY,
    husbandry_data_id bigint NOT NULL REFERENCES husbandry_data(id) ON DELETE CASCADE,
    
    supplement_name varchar(30) NOT NULL,
    supplement_dosage_grams numeric(10,2) NOT NULL CHECK (supplement_dosage_grams >= 0),
    
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW()
);

-- 4. Performance Optimization Indices
CREATE INDEX IF NOT EXISTS idx_husbandry_data_tank_id ON husbandry_data(tank_id);
CREATE INDEX IF NOT EXISTS idx_husbandry_data_observation_ts ON husbandry_data(observation_timestamp);
CREATE INDEX IF NOT EXISTS idx_husbandry_feeds_data_id ON husbandry_feeds(husbandry_data_id);
CREATE INDEX IF NOT EXISTS idx_husbandry_supplements_data_id ON husbandry_supplements(husbandry_data_id);

COMMIT;