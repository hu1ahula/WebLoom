-- name: CreateTask :one
INSERT INTO tasks (id, name, dataset_id, definition, cron, priority, enabled)
VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING *;

-- name: UpdateTask :one
UPDATE tasks SET name=$2, dataset_id=$3, definition=$4,
    cron=$5, priority=$6, enabled=$7, updated_at=now()
WHERE id=$1 AND deleted_at IS NULL RETURNING *;

-- name: SkillInUse :one
SELECT EXISTS (
    SELECT 1 FROM tasks WHERE deleted_at IS NULL
    AND (definition #> '{capabilities,skills}') ? sqlc.arg(skill_name)::text
    UNION ALL
    SELECT 1 FROM task_runs WHERE status IN ('queued','starting') AND container_id IS NULL
    AND (task_snapshot #> '{capabilities,skills}') ? sqlc.arg(skill_name)::text
) AS in_use;

-- name: GetTask :one
SELECT * FROM tasks WHERE id=$1 AND deleted_at IS NULL;

-- name: ListTasks :many
WITH page AS (
    SELECT id, count(*) OVER () AS total_count
    FROM tasks
    WHERE deleted_at IS NULL
      AND (sqlc.arg(search)::text = '' OR strpos(lower(name), lower(sqlc.arg(search)::text)) > 0)
      AND (sqlc.narg(filter_dataset)::uuid IS NULL OR dataset_id = sqlc.narg(filter_dataset)::uuid)
      AND (sqlc.arg(schedule_type)::text = '' OR sqlc.arg(schedule_type)::text =
           CASE WHEN cron IS NULL THEN 'manual' WHEN enabled THEN 'scheduled' ELSE 'paused' END)
    ORDER BY created_at DESC, id DESC LIMIT $1 OFFSET $2
)
SELECT sqlc.embed(t), d.name AS dataset_name, p.total_count,
       coalesce((SELECT jsonb_build_object('id', r.id, 'status', r.status,
                        'createdAt', r.created_at, 'finishedAt', r.finished_at)
                 FROM task_runs r WHERE r.task_id = t.id
                 ORDER BY r.created_at DESC, r.id DESC LIMIT 1), 'null'::jsonb)::jsonb AS latest_run
FROM page p JOIN tasks t ON t.id = p.id JOIN datasets d ON d.id = t.dataset_id
ORDER BY t.created_at DESC, t.id DESC;

-- name: SetTaskEnabled :one
UPDATE tasks SET enabled=$2, updated_at=now() WHERE id=$1 AND deleted_at IS NULL RETURNING *;

-- name: ScheduledTasks :many
SELECT id, cron, updated_at FROM tasks WHERE deleted_at IS NULL AND enabled AND cron IS NOT NULL;

-- name: DeleteTask :execrows
UPDATE tasks SET deleted_at=now(), updated_at=now(), enabled=false WHERE id=$1 AND deleted_at IS NULL;
