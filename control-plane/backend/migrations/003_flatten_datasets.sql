-- +goose Up
-- Keep v1 IDs. For v2+ derive the same independent ID for tasks and immutable
-- snapshots. Any collision aborts the migration when the PK is checked.
-- +goose StatementBegin
CREATE FUNCTION dataset_key(original_id uuid, legacy_version integer) RETURNS uuid
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT CASE WHEN legacy_version > 1
        THEN md5('crawler:dataset:' || original_id::text || ':' || legacy_version::text)::uuid
        ELSE original_id END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION run_dataset_id(snapshot jsonb) RETURNS uuid
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT dataset_key((snapshot #>> '{output,datasetId}')::uuid,
                       (snapshot #>> '{output,schemaVersion}')::integer)
$$;
-- +goose StatementEnd

ALTER TABLE tasks DROP CONSTRAINT tasks_dataset_id_schema_version_fkey;
DROP INDEX tasks_dataset;
UPDATE tasks SET dataset_id = dataset_key(dataset_id, schema_version) WHERE schema_version > 1;
UPDATE datasets SET id = dataset_key(id, schema_version),
    name = left(name, 200 - length('_V' || schema_version::text)) || '_V' || schema_version::text
    WHERE schema_version > 1;

ALTER TABLE tasks DROP COLUMN schema_version;
ALTER TABLE datasets DROP CONSTRAINT datasets_pkey;
ALTER TABLE datasets DROP COLUMN schema_version;
ALTER TABLE datasets DROP COLUMN identity_fields;
ALTER TABLE datasets ADD PRIMARY KEY (id);
ALTER TABLE tasks ADD CONSTRAINT tasks_dataset_id_fkey FOREIGN KEY (dataset_id) REFERENCES datasets(id);
CREATE INDEX tasks_dataset ON tasks(dataset_id);
CREATE INDEX runs_dataset ON task_runs (run_dataset_id(task_snapshot));

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'Migration 003 cannot reconstruct old identity fields; restore the pre-migration backup';
END $$;
-- +goose StatementEnd
