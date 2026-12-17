-- name: CreateDataset :one
INSERT INTO datasets(id, name, description, json_schema) VALUES ($1, $2, $3, $4) RETURNING *;

-- name: GetDataset :one
SELECT * FROM datasets WHERE id = $1;

-- name: ListDatasets :many
WITH page AS (
    SELECT d.*, count(*) OVER () AS total_count
    FROM datasets d
    WHERE (sqlc.narg(filter_id)::uuid IS NULL OR d.id = sqlc.narg(filter_id))
      AND strpos(lower(d.name), lower(sqlc.arg(search)::text)) > 0
    ORDER BY d.created_at DESC, d.id DESC LIMIT $1 OFFSET $2
)
SELECT p.*, (SELECT count(*) FROM tasks t WHERE t.dataset_id = p.id AND t.deleted_at IS NULL) AS task_count,
       EXISTS (
           SELECT 1 FROM tasks t WHERE t.dataset_id = p.id
           UNION ALL
           SELECT 1 FROM task_runs r WHERE run_dataset_id(r.task_snapshot) = p.id
       ) AS locked
FROM page p ORDER BY p.created_at DESC, p.id DESC;

-- name: DatasetTasks :many
SELECT id, name, enabled, created_at, count(*) OVER () AS total_count
FROM tasks WHERE dataset_id = $1 AND deleted_at IS NULL
ORDER BY created_at DESC, id DESC LIMIT $2 OFFSET $3;

-- name: LockDataset :one
SELECT id FROM datasets WHERE id = $1 FOR UPDATE;

-- name: DatasetInUse :one
SELECT EXISTS (
    SELECT 1 FROM tasks WHERE dataset_id = $1
    UNION ALL
    SELECT 1 FROM task_runs WHERE run_dataset_id(task_snapshot) = $1
) AS used;

-- name: UpdateDataset :one
UPDATE datasets SET name = $2, description = $3, json_schema = $4, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteDataset :exec
DELETE FROM datasets WHERE id = $1;
