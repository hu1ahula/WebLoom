-- name: AppendRecords :execrows
-- One statement is one atomic PostgreSQL transaction. The array is only
-- a transport parameter; every object becomes a separate row.
INSERT INTO dataset_records (run_id, data, submitted_at)
SELECT sqlc.arg(run_id)::uuid, item::jsonb, sqlc.arg(submitted_at)::timestamptz
FROM unnest(sqlc.arg(objects)::text[]) AS items(item);
