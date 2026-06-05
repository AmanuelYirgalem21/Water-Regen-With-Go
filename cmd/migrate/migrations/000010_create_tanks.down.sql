BEGIN;

DROP INDEX IF EXISTS idx_tanks_strain;

DROP TABLE IF EXISTS tanks;

-- PostgreSQL requires the table using an enum to be dropped before the type can be deleted
DROP TYPE IF EXISTS shrimp_strain;

COMMIT;