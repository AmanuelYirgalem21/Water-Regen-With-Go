BEGIN;

CREATE TABLE IF NOT EXISTS estimated_harvests (
    id bigserial PRIMARY KEY,
    tank_id bigint NOT NULL,
    range_start timestamp(0) with time zone NOT NULL,
    range_end timestamp(0) with time zone NOT NULL,
    fcr numeric(3,1) NOT NULL CHECK (fcr > 0),
    avg_body_weight_grams numeric(6,2) NOT NULL CHECK (avg_body_weight_grams > 0),
    feed_added_kg numeric(8,2) NOT NULL CHECK (feed_added_kg >= 0),
    estimated_count_pcs bigint NOT NULL CHECK (estimated_count_pcs >= 0),
    estimated_harvest_kg numeric(10,2) NOT NULL CHECK (estimated_harvest_kg >= 0),
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),
    updated_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),

    -- 1:M structural cascading link back to the parent tank asset
    CONSTRAINT fk_estimated_harvests_tank_id 
        FOREIGN KEY (tank_id) 
        REFERENCES tanks(id) 
        ON DELETE CASCADE,
        
    -- Business Check: The endpoint timeframe must be sequential or equal to start timeframe
    CONSTRAINT check_valid_harvest_date_range 
        CHECK (range_end >= range_start),

    -- Strict Safety Guard: Neither value can sit ahead of the current db execution clock runtime context
    CONSTRAINT check_range_start_not_future 
        CHECK (range_start <= NOW()),
        
    CONSTRAINT check_range_end_not_future 
        CHECK (range_end <= NOW())
);

-- Index targeting rapid chronological extraction of estimation historical logs per tank
CREATE INDEX IF NOT EXISTS idx_estimated_harvests_tank_range ON estimated_harvests(tank_id, range_end DESC);

COMMIT;