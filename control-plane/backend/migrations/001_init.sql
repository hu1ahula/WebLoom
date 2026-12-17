-- +goose Up
CREATE TABLE datasets (
    id uuid NOT NULL,
    name varchar(200) NOT NULL CHECK (btrim(name) <> ''),
    description text NOT NULL CHECK (btrim(description) <> ''),
    schema_version integer NOT NULL DEFAULT 1 CHECK (schema_version > 0),
    fields jsonb NOT NULL CHECK (jsonb_typeof(fields) = 'array' AND jsonb_array_length(fields) > 0),
    identity_fields text[] NOT NULL CHECK (cardinality(identity_fields) > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (id, schema_version)
);

CREATE TABLE tasks (
    id uuid PRIMARY KEY,
    name varchar(200) NOT NULL CHECK (btrim(name) <> ''),
    dataset_id uuid NOT NULL,
    schema_version integer NOT NULL,
    definition jsonb NOT NULL CHECK (jsonb_typeof(definition) = 'object'),
    cron varchar(100),
    priority integer NOT NULL DEFAULT 0,
    enabled boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz,
    FOREIGN KEY (dataset_id, schema_version) REFERENCES datasets(id, schema_version)
);
CREATE INDEX tasks_dataset ON tasks(dataset_id, schema_version);

CREATE TABLE task_runs (
    id uuid PRIMARY KEY,
    task_id uuid NOT NULL REFERENCES tasks(id),
    trigger_type varchar(20) NOT NULL CHECK (trigger_type IN ('manual','scheduled','api')),
    status varchar(20) NOT NULL DEFAULT 'queued' CHECK (status IN
        ('queued','starting','running','cancelling','completed','failed','cancelled','timeout')),
    priority integer NOT NULL DEFAULT 0,
    task_snapshot jsonb NOT NULL CHECK (jsonb_typeof(task_snapshot) = 'object'),
    result jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(result) = 'object'),
    container_id text,
    created_at timestamptz NOT NULL DEFAULT now(),
    started_at timestamptz,
    finished_at timestamptz,
    CHECK ((status IN ('completed','failed','cancelled','timeout')) = (finished_at IS NOT NULL))
);
CREATE INDEX runs_queue ON task_runs(priority DESC, created_at, id) WHERE status = 'queued';
CREATE INDEX runs_active ON task_runs(task_id) WHERE status IN ('starting','running','cancelling');
CREATE INDEX runs_history ON task_runs(task_id, created_at DESC);

-- +goose Down
DROP TABLE task_runs;
DROP TABLE tasks;
DROP TABLE datasets;
