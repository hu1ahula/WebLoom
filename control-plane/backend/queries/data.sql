-- name: RecordTasks :many
-- A renamed task has one choice: its most recent name in this dataset.
SELECT recent.task_id AS id, recent.name FROM (
    SELECT DISTINCT ON (t.task_id) t.task_id,
           coalesce(t.task_snapshot #>> '{instruction,name}', '')::text AS name
    FROM task_runs t
    WHERE run_dataset_id(t.task_snapshot) = sqlc.arg(dataset_id)::uuid
      AND EXISTS (SELECT 1 FROM dataset_records r WHERE r.run_id = t.id)
    ORDER BY t.task_id, t.created_at DESC, t.id DESC
) recent
WHERE strpos(lower(recent.name || ' ' || recent.task_id::text), lower(sqlc.arg(search)::text)) > 0
ORDER BY recent.name, recent.task_id LIMIT $1 OFFSET $2;

-- name: RecordRuns :many
SELECT t.id, t.created_at FROM task_runs t
WHERE run_dataset_id(t.task_snapshot) = sqlc.arg(dataset_id)::uuid
  AND (sqlc.narg(task_id)::uuid IS NULL OR t.task_id = sqlc.narg(task_id))
  AND strpos(t.id::text, lower(sqlc.arg(search)::text)) > 0
  AND EXISTS (SELECT 1 FROM dataset_records r WHERE r.run_id = t.id)
ORDER BY t.created_at DESC, t.id DESC LIMIT $1 OFFSET $2;

-- name: ListRecords :many
-- Only the streaming reader may pass 0 as the unbounded limit.
SELECT r.data, r.submitted_at FROM dataset_records r JOIN task_runs t ON t.id = r.run_id
WHERE run_dataset_id(t.task_snapshot) = sqlc.arg(dataset_id)::uuid
  AND (sqlc.narg(task_id)::uuid IS NULL OR t.task_id = sqlc.narg(task_id))
  AND (sqlc.narg(run_id)::uuid IS NULL OR t.id = sqlc.narg(run_id))
  AND (sqlc.narg(since)::timestamptz IS NULL OR r.submitted_at >= sqlc.narg(since))
  AND (sqlc.narg(until)::timestamptz IS NULL OR r.submitted_at < sqlc.narg(until))
  AND (sqlc.arg(search)::text = '' OR EXISTS (
      SELECT 1 FROM jsonb_each_text(r.data) AS field WHERE strpos(lower(field.value), lower(sqlc.arg(search)::text)) > 0))
ORDER BY r.submitted_at DESC, r.run_id DESC, r.data
LIMIT nullif(sqlc.arg(page_size)::integer, 0) OFFSET sqlc.arg(page_offset)::integer;

-- name: CountRecords :one
SELECT count(*) FROM dataset_records r JOIN task_runs t ON t.id = r.run_id
WHERE run_dataset_id(t.task_snapshot) = sqlc.arg(dataset_id)::uuid
  AND (sqlc.narg(task_id)::uuid IS NULL OR t.task_id = sqlc.narg(task_id))
  AND (sqlc.narg(run_id)::uuid IS NULL OR t.id = sqlc.narg(run_id))
  AND (sqlc.narg(since)::timestamptz IS NULL OR r.submitted_at >= sqlc.narg(since))
  AND (sqlc.narg(until)::timestamptz IS NULL OR r.submitted_at < sqlc.narg(until))
  AND (sqlc.arg(search)::text = '' OR EXISTS (
      SELECT 1 FROM jsonb_each_text(r.data) AS field WHERE strpos(lower(field.value), lower(sqlc.arg(search)::text)) > 0));
