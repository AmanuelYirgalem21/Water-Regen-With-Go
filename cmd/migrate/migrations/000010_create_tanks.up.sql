BEGIN;

CREATE TYPE shrimp_strain AS ENUM ('sis-1', 'sis-2', 'sis-3', 'sis-4');

CREATE TABLE IF NOT EXISTS tanks (
    id bigserial PRIMARY KEY,
    tank_name varchar(100) NOT NULL,
    strain shrimp_strain NOT NULL,
    avg_body_weight_at_stocking numeric(20,2) NOT NULL CHECK (avg_body_weight_at_stocking > 0),
    number_stocked integer NOT NULL CHECK (number_stocked >= 0),
    water_temperature numeric(6,2),
    salinity numeric(6,2) CHECK (salinity >= 0),
    dissolved_oxygen numeric(6,2),
    ph numeric(6,2),
    nh4_ammonia numeric(6,2),
    no2_nitrite numeric(6,2),
    alkalinity numeric(6,2),
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),
    updated_at timestamp(0) with time zone NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_tanks_strain ON tanks(strain);

COMMIT;