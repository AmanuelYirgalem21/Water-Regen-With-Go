BEGIN;

-- Drop the recurring condition index optimizations explicitly
DROP INDEX IF EXISTS idx_recurring_conditions_end_date;
DROP INDEX IF EXISTS idx_recurring_conditions_tank_id;

-- Drop the core tracking table safely
DROP TABLE IF EXISTS recurring_conditions;

COMMIT;