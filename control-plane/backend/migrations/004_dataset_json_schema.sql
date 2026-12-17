-- +goose Up
-- In-place conversion inside the goose transaction. No task or run is rewritten.
ALTER TABLE datasets DROP CONSTRAINT datasets_fields_check;

-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS (
        SELECT 1 FROM datasets d, jsonb_array_elements(d.fields) f
        WHERE (jsonb_typeof(f) = 'object'
            AND f->>'name' ~ '^[a-zA-Z][a-zA-Z0-9_]{0,63}$'
            AND f->>'type' IN ('string','integer','number','boolean','array')
            AND jsonb_typeof(f->'required') = 'boolean'
            AND length(coalesce(f->>'label','')) <= 100) IS NOT TRUE
    ) OR EXISTS (
        SELECT 1 FROM datasets d WHERE jsonb_array_length(fields) > 4096
            OR jsonb_array_length(fields) <> (SELECT count(DISTINCT f->>'name') FROM jsonb_array_elements(d.fields) f)
    ) THEN
        RAISE EXCEPTION 'Invalid, duplicate or excessive dataset fields; migration 004 aborted';
    END IF;
END $$;
-- +goose StatementEnd

UPDATE datasets d SET fields = (
    SELECT jsonb_build_object(
        'type', 'object', 'additionalProperties', false,
        'properties', jsonb_object_agg(f->>'name',
            jsonb_strip_nulls(jsonb_build_object(
                'type', f->>'type', 'description', coalesce(f->>'description', ''),
                'title', nullif(f->>'label', ''),
                'items', CASE WHEN f->>'type' = 'array' THEN jsonb_build_object('type','string') END,
                'minLength', CASE WHEN f->>'type' = 'string' AND (f->>'required')::boolean THEN 1 END
            ))),
        'required', coalesce(jsonb_agg(f->>'name' ORDER BY pos) FILTER (WHERE (f->>'required')::boolean), '[]'::jsonb),
        'x-order', jsonb_agg(f->>'name' ORDER BY pos)
    ) FROM jsonb_array_elements(d.fields) WITH ORDINALITY AS items(f, pos)
);
ALTER TABLE datasets RENAME COLUMN fields TO json_schema;
ALTER TABLE datasets ADD CONSTRAINT datasets_schema_check CHECK (
    (json_schema->>'type' = 'object' AND jsonb_typeof(json_schema->'properties') = 'object'
      AND json_schema->'properties' <> '{}'::jsonb) IS TRUE
);

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'Nested schemas cannot be downgraded; restore the pre-004 backup';
END $$;
-- +goose StatementEnd
