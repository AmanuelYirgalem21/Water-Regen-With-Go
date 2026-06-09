BEGIN;

-- Create the Core Conditions and Alert Configurations Table
CREATE TABLE IF NOT EXISTS feed_and_alert_conditions (
    id bigserial PRIMARY KEY,
    tank_id bigint NOT NULL REFERENCES tanks(id) ON DELETE CASCADE,
    
    -- Descriptive configuration naming parameters
    condition_name varchar(255) NOT NULL,
    
    -- Strict evaluation rules isolating condition types
    condition_type varchar(20) NOT NULL CHECK (condition_type IN ('feed', 'alert')),
    
    -- Strict sensor metrics bounds validation mapping
    sensor_type varchar(30) NOT NULL CHECK (sensor_type IN (
        'DO', 'PH', 'NH4', 'NO2', 'ALK', 'WATER TEMPERATURE'
    )),
    
    -- Evaluation operators string mappings
    comparison_operator varchar(5) NOT NULL CHECK (comparison_operator IN (
        '>=', '<=', '>', '<'
    )),
    
    -- The threshold boundary numeric benchmark variable (X)
    threshold_value numeric(10,2) NOT NULL,
    
    -- Nullable recommendation content fields tied to conditional context actions
    recommendations text,
    
    -- Administrative infrastructure tracking timestamps
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),
    updated_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),

    -- Business Rule Guard Constraint: 
    -- If condition_type is 'feed', recommendations MUST be provided.
    -- If condition_type is 'alert', recommendations MUST be null.
    CONSTRAINT chk_recommendations_by_type CHECK (
        (condition_type = 'alert' AND recommendations IS NULL) OR
        (condition_type = 'feed' AND recommendations IS NOT NULL AND TRIM(recommendations) != '')
    )
);

-- Performance and Relational Lookup Optimization Indices
CREATE INDEX IF NOT EXISTS idx_feed_alert_conditions_tank_id ON feed_and_alert_conditions(tank_id);
CREATE INDEX IF NOT EXISTS idx_feed_alert_conditions_type_sensor ON feed_and_alert_conditions(condition_type, sensor_type);

COMMIT;