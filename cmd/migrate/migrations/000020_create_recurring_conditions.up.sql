BEGIN;

-- Create the Core Recurring Conditions and Schedules Table
CREATE TABLE IF NOT EXISTS recurring_conditions (
    id bigserial PRIMARY KEY,
    tank_id bigint NOT NULL REFERENCES tanks(id) ON DELETE CASCADE,
    
    -- Descriptive configuration naming parameters
    condition_name varchar(255) NOT NULL,
    
    -- Numerical multiplier tracking variable (e.g., 1, 2, 3)
    recurrence_value integer NOT NULL CHECK (recurrence_value > 0),
    
    -- Dynamic temporal mapping scale baseline tracking configurations
    recurrence_unit varchar(10) NOT NULL CHECK (recurrence_unit IN (
        'days', 'weeks', 'months', 'years'
    )),
    
    -- Boundary rules: The operational end date must be set in the future relative to creation
    end_date timestamp(0) with time zone NOT NULL CHECK (end_date > NOW()),
    
    -- The informational content body payload dispatched upon schedule hit triggers
    notification_message text NOT NULL CHECK (TRIM(notification_message) != ''),
    
    -- Administrative infrastructure tracking timestamps
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),
    updated_at timestamp(0) with time zone NOT NULL DEFAULT NOW()
);

-- Performance and Relational Lookup Optimization Indices
CREATE INDEX IF NOT EXISTS idx_recurring_conditions_tank_id ON recurring_conditions(tank_id);
CREATE INDEX IF NOT EXISTS idx_recurring_conditions_end_date ON recurring_conditions(end_date);

COMMIT;