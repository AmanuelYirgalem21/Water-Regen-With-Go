BEGIN;

-- Create the Core Feed Increase Conditions Table
CREATE TABLE IF NOT EXISTS feed_increase_conditions (
    id bigserial PRIMARY KEY,
    tank_id bigint NOT NULL REFERENCES tanks(id) ON DELETE CASCADE,
    
    -- Descriptive configuration naming parameters
    condition_name varchar(255) NOT NULL,
    
    -- Reference Start Time: 24-hour clock baseline hour (0 = Midnight, 13 = 1 PM, etc.)
    start_hour integer NOT NULL CHECK (start_hour >= 0 AND start_hour <= 23),
    
    -- Number of recommended feedings to space across the 24-hour window block frequency
    recommendations_per_day integer NOT NULL CHECK (recommendations_per_day > 0),
    
    -- Administrative infrastructure tracking timestamps
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),
    updated_at timestamp(0) with time zone NOT NULL DEFAULT NOW()
);

-- Performance and Relational Lookup Optimization Indices
CREATE INDEX IF NOT EXISTS idx_feed_increase_conditions_tank_id ON feed_increase_conditions(tank_id);
CREATE INDEX IF NOT EXISTS idx_feed_increase_conditions_start_hour ON feed_increase_conditions(start_hour);

COMMIT;