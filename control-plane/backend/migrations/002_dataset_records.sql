-- +goose Up
-- Raw observations are append-only. Repeated submissions and replays may add identical rows.
CREATE TABLE dataset_records (
    run_id uuid NOT NULL REFERENCES task_runs(id),
    data jsonb NOT NULL CHECK (jsonb_typeof(data) = 'object'),
    submitted_at timestamptz NOT NULL
);

CREATE INDEX dataset_records_run ON dataset_records(run_id);

-- +goose Down
DROP TABLE dataset_records;
