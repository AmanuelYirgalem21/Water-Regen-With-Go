-- PostgreSQL does not support dropping a value directly from an existing ENUM type.
-- To rollback, manual table restructuring would be required to remove values safely.
SELECT 1;