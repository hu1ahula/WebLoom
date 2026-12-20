package run

import (
	"encoding/json"
	"time"

	"crawler/control-plane/internal/dataset"
	"crawler/control-plane/internal/store"
	"crawler/control-plane/internal/task"
	"github.com/google/uuid"
)

// Build only the documented Worker input. Model IDs and credentials are runtime settings.
func Snapshot(t store.Task, ds store.Dataset, schema *dataset.Schema, d task.Definition, id uuid.UUID, at time.Time) (json.RawMessage, error) {
	capabilities := map[string]any{
		"browser": d.Capabilities.Browser, "tools": []string{"submit_records"},
		"skills": append([]string{}, d.Capabilities.Skills...),
	}
	// Older Workers reject unknown fields even for an empty selection.
	if names := d.Capabilities.Environment; len(names) > 0 {
		capabilities["environment"] = names
	}
	return json.Marshal(map[string]any{
		"metadata": map[string]any{"taskId": t.ID, "runId": id, "createdAt": at.UTC()},
		"instruction": struct {
			Name string `json:"name"`
			task.Instruction
		}{t.Name, d.Instruction},
		"parameters": d.Parameters,
		"output": map[string]any{
			"datasetId": ds.ID, "recordDescription": ds.Description,
			"jsonSchema": schema.Definition(false), "acquisition": d.Acquisition,
		},
		"capabilities": capabilities,
		"model":        map[string]string{"profile": "default-model", "thinkingLevel": d.Model.ThinkingLevel},
		"limits":       d.Limits, "checkpoint": nil,
	})
}
