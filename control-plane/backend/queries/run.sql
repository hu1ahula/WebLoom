-- name: Enqueue :one
INSERT INTO task_runs (id, task_id, trigger_type, priority, task_snapshot, result, created_at)
SELECT $1, t.id, sqlc.arg(trigger_type)::varchar, t.priority, sqlc.arg(snapshot)::jsonb,
       jsonb_build_object('model', sqlc.arg(model)::text), sqlc.arg(created_at)::timestamptz
FROM tasks t WHERE t.id=sqlc.arg(task_id) AND t.deleted_at IS NULL AND t.updated_at=sqlc.arg(task_updated_at)
 AND (sqlc.arg(trigger_type)::varchar <> 'scheduled' OR
      (t.enabled AND t.cron IS NOT NULL AND NOT EXISTS (
          SELECT 1 FROM task_runs r WHERE r.task_id=t.id AND r.status IN ('queued','starting','running','cancelling')
      )))
FOR SHARE OF t
RETURNING *;

-- name: ClaimNextForDispatch :one
WITH next_run AS (
    SELECT id FROM task_runs WHERE status='queued'
    ORDER BY priority DESC, created_at, id FOR UPDATE SKIP LOCKED LIMIT 1
)
UPDATE task_runs SET status='starting' WHERE id IN (SELECT id FROM next_run)
-- Only the dispatch copy is upgraded. The stored historical snapshot is immutable.
RETURNING id, task_id, trigger_type, status, priority,
    (CASE WHEN task_snapshot #>> '{output,schemaVersion}' IS NOT NULL THEN
        jsonb_set(task_snapshot, '{output,datasetId}', to_jsonb(run_dataset_id(task_snapshot)))
            #- '{output,schemaVersion}' #- '{output,identityFields}'
        ELSE task_snapshot END)::jsonb AS task_snapshot,
    result, container_id, created_at, started_at, finished_at;

-- name: AttachContainer :execrows
UPDATE task_runs SET container_id=$2 WHERE id=$1 AND status='starting' AND container_id IS NULL;

-- name: MarkRunning :execrows
UPDATE task_runs SET status='running', started_at=GREATEST(created_at, LEAST(now(), sqlc.arg(event_time)::timestamptz))
WHERE id=sqlc.arg(id) AND status='starting' AND container_id IS NOT NULL;

-- name: Finish :execrows
UPDATE task_runs SET
    status=CASE WHEN status='cancelling' THEN 'cancelled' ELSE sqlc.arg(status)::varchar END,
    result=result || sqlc.arg(result)::jsonb || CASE WHEN status='cancelling'
        THEN '{"status":"cancelled","reason":"用户取消"}'::jsonb ELSE '{}'::jsonb END,
    finished_at=now()
WHERE id=sqlc.arg(id) AND status IN ('starting','running','cancelling');

-- name: CancelRun :one
UPDATE task_runs SET
    status=CASE WHEN status='queued' THEN 'cancelled' ELSE 'cancelling' END,
    result=CASE WHEN status='queued' THEN result || '{"status":"cancelled","reason":"用户取消"}'::jsonb ELSE result END,
    finished_at=CASE WHEN status='queued' THEN now() ELSE NULL END
WHERE id=$1 AND status IN ('queued','starting','running','cancelling') RETURNING status;

-- name: SetPriority :one
UPDATE task_runs SET priority=$2 WHERE id=$1 AND status='queued' RETURNING priority;

-- name: ActiveRuns :many
SELECT * FROM task_runs WHERE status IN ('starting','running','cancelling');

-- name: RunStatus :one
SELECT status FROM task_runs WHERE id=$1;

-- name: RequeueUnattached :execrows
UPDATE task_runs SET status='queued' WHERE id=$1 AND status='starting' AND container_id IS NULL;

-- name: GetRun :one
SELECT * FROM task_runs WHERE id=$1;

-- name: ListRuns :many
-- Keep the window narrow. Load the result and historical name only for the requested page.
WITH matches AS (
    SELECT id, count(*) OVER () AS total_count,
           row_number() OVER (ORDER BY
               CASE WHEN sqlc.arg(filter_status)::text='queued' THEN priority END DESC,
               CASE WHEN sqlc.arg(filter_status)::text='queued' THEN created_at END,
               CASE WHEN sqlc.arg(filter_status)::text='queued' THEN id END,
               created_at DESC,id DESC) AS position
    FROM task_runs
    WHERE (sqlc.narg(filter_task)::uuid IS NULL OR task_id=sqlc.narg(filter_task)::uuid)
      AND (sqlc.arg(filter_status)::text='' OR status=sqlc.arg(filter_status)::text)
      AND (sqlc.arg(trigger)::text='' OR trigger_type=sqlc.arg(trigger)::text)
      AND (sqlc.narg(since)::timestamptz IS NULL OR created_at >= sqlc.narg(since)::timestamptz)
      AND (sqlc.narg(until)::timestamptz IS NULL OR created_at < sqlc.narg(until)::timestamptz)
      AND (sqlc.arg(search)::text='' OR strpos(id::text, lower(sqlc.arg(search)::text))>0
           OR strpos(lower(task_snapshot #>> '{instruction,name}'), lower(sqlc.arg(search)::text))>0)
      AND (sqlc.narg(finished_since)::timestamptz IS NULL OR finished_at >= sqlc.narg(finished_since))
      AND (sqlc.narg(finished_until)::timestamptz IS NULL OR finished_at < sqlc.narg(finished_until))
    ORDER BY position LIMIT $1 OFFSET $2
)
SELECT r.id,r.task_id,r.trigger_type,r.status,r.priority,r.container_id,r.result,r.created_at,r.started_at,r.finished_at,
       coalesce(r.task_snapshot #>> '{instruction,name}', '')::text AS task_name, m.total_count
FROM matches m JOIN task_runs r ON r.id=m.id
ORDER BY m.position;

-- name: ListRunRecords :many
-- Records submitted together have no sequence number. Preserve duplicates.
SELECT data, submitted_at FROM dataset_records WHERE run_id=$1
ORDER BY submitted_at, data LIMIT $2 OFFSET $3;

-- name: CountRunRecords :one
SELECT count(*) FROM dataset_records WHERE run_id=$1;
