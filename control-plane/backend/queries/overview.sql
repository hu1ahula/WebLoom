-- name: OverviewLive :one
SELECT count(*) FILTER (WHERE status='running') AS running,
       count(*) FILTER (WHERE status='starting') AS starting,
       count(*) FILTER (WHERE status='cancelling') AS cancelling,
       count(*) FILTER (WHERE status='queued') AS queued,
       count(*) FILTER (WHERE status='completed') AS completed,
       count(*) FILTER (WHERE status='failed') AS failed,
       count(*) FILTER (WHERE status='timeout') AS timeout
FROM task_runs
WHERE status IN ('running','starting','cancelling','queued')
   OR (finished_at >= sqlc.arg(today)::timestamptz AND finished_at < sqlc.arg(as_of)::timestamptz);

-- name: OverviewSchedules :many
SELECT id, name, cron FROM tasks WHERE deleted_at IS NULL AND enabled AND cron IS NOT NULL;

-- name: OverviewStats :many
-- Both series share one snapshot. Count raw records independently of executions.
WITH executions AS (
    SELECT width_bucket(t.finished_at, sqlc.arg(bounds)::timestamptz[]) AS slot, t.status,
           CASE WHEN jsonb_typeof(t.result->'model')='string' THEN t.result->>'model' ELSE '' END AS model,
           CASE WHEN jsonb_typeof(t.result #> '{usage,totalTokens}')='number'
                THEN (t.result #>> '{usage,totalTokens}')::numeric
                WHEN t.result #> '{usage,totalTokens}' IS NULL AND jsonb_typeof(t.result->'tokens')='number'
                THEN (t.result->>'tokens')::numeric END AS tokens,
           CASE WHEN t.result #>> '{cost,currency}'='USD' AND jsonb_typeof(t.result #> '{cost,total}')='number'
                THEN (t.result #>> '{cost,total}')::numeric END AS usd
    FROM task_runs t
    WHERE t.finished_at >= sqlc.arg(start_at)::timestamptz AND t.finished_at < sqlc.arg(end_at)::timestamptz
)
SELECT e.slot::int AS bucket, e.model::text AS model, 0::bigint AS records,
       count(*) AS runs,
       count(*) FILTER (WHERE e.status='completed') AS completed,
       count(*) FILTER (WHERE e.status='failed') AS failed,
       count(*) FILTER (WHERE e.status='timeout') AS timeout,
       coalesce(sum(e.tokens) FILTER (WHERE e.tokens >= 0 AND e.tokens = trunc(e.tokens)),0)::bigint AS tokens,
       count(*) FILTER (WHERE e.tokens >= 0 AND e.tokens = trunc(e.tokens)) AS token_known,
       coalesce(sum(e.usd) FILTER (WHERE e.usd >= 0),0)::float8 AS cost,
       count(*) FILTER (WHERE e.usd >= 0) AS cost_known
FROM executions e GROUP BY e.slot, e.model
UNION ALL
SELECT width_bucket(r.submitted_at, sqlc.arg(bounds)::timestamptz[]), '', count(*), 0, 0, 0, 0, 0, 0, 0, 0
FROM dataset_records r
WHERE r.submitted_at >= sqlc.arg(start_at) AND r.submitted_at < sqlc.arg(end_at)
GROUP BY 1;
