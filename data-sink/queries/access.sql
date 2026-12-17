-- name: CheckAccess :one
-- PostgreSQL checks SELECT privileges even with WHERE false. No business rows
-- are read, and the insert privilege check does not issue a trial write.
SELECT NOT EXISTS (
    SELECT run_id, data, submitted_at
    FROM dataset_records WHERE false
) AND has_table_privilege('dataset_records', 'INSERT') AS can_insert,
-- Older drafts of migration 002 required event_id and/or dataset metadata.
-- Detect incompatible tables before joining the group, without a trial INSERT.
NOT EXISTS (
    SELECT 1 FROM pg_catalog.pg_attribute
    WHERE attrelid = 'dataset_records'::regclass AND attnum > 0 AND NOT attisdropped
      AND attnotnull AND NOT atthasdef AND attidentity = ''
      AND attname NOT IN ('run_id', 'data', 'submitted_at')
) AS compatible;
