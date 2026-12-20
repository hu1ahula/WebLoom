package run

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	platform "crawler/control-plane/internal"
	"crawler/control-plane/internal/store"
	"crawler/control-plane/internal/task"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrChanged = errors.New("任务已修改，请重新提交")
var ErrState = errors.New("执行状态不允许该操作")

func Create(ctx context.Context, q *store.Queries, c platform.Config, taskID uuid.UUID) (store.TaskRun, error) {
	return enqueue(ctx, q, c, taskID, nil)
}

func Schedule(ctx context.Context, q *store.Queries, c platform.Config, job store.ScheduledTasksRow) (store.TaskRun, error) {
	return enqueue(ctx, q, c, job.ID, &job)
}

func enqueue(ctx context.Context, q *store.Queries, c platform.Config, taskID uuid.UUID, job *store.ScheduledTasksRow) (store.TaskRun, error) {
	var zero store.TaskRun
	t, err := q.GetTask(ctx, taskID)
	if err != nil {
		return zero, err
	}
	trigger := "manual"
	if job != nil {
		if !t.Enabled || t.Cron == nil || job.Cron == nil || *t.Cron != *job.Cron || !t.UpdatedAt.Equal(job.UpdatedAt) {
			return zero, ErrChanged
		}
		trigger = "scheduled"
	}
	ds, schema, err := task.Schema(ctx, q, t.DatasetID)
	if err != nil {
		return zero, err
	}
	var d task.Definition
	if err = json.Unmarshal(t.Definition, &d); err != nil {
		return zero, err
	}
	if err = d.Validate(c, schema); err != nil {
		return zero, err
	}
	release, err := c.Library.Acquire(ctx, d.Capabilities.Skills)
	if err != nil {
		return zero, store.Invalid(err.Error())
	}
	defer release()
	if _, err = c.WorkerEnv(d.Model.ID, d.Capabilities.Browser.Enabled); err != nil {
		return zero, store.Invalid(err.Error())
	}
	id, err := uuid.NewV7()
	if err != nil {
		return zero, err
	}
	at := time.Now().UTC().Truncate(time.Microsecond)
	snapshot, err := Snapshot(t, ds, schema, d, id, at)
	if err != nil {
		return zero, err
	}
	// Pin the non-secret model ID in the initial result until Worker replaces it with its final summary.
	r, err := q.Enqueue(ctx, store.EnqueueParams{
		ID: id, TaskID: taskID, TaskUpdatedAt: t.UpdatedAt, TriggerType: trigger,
		CreatedAt: at, Snapshot: snapshot, Model: d.Model.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return zero, ErrChanged
	}
	return r, err
}

// SkillNames reads the immutable selection, never the Task's current definition.
func SkillNames(r store.TaskRun) ([]string, error) {
	var input struct{ Capabilities struct{ Skills []string } }
	if json.Unmarshal(r.TaskSnapshot, &input) != nil {
		return nil, errors.New("执行快照中的 Skill 列表无效")
	}
	return input.Capabilities.Skills, nil
}

func Environment(c platform.Config, r store.TaskRun) ([]string, error) {
	var ref struct{ Model string }
	var input struct {
		Metadata     struct{ RunID, TaskID uuid.UUID }
		Capabilities struct {
			Browser     task.Browser
			Environment []string
		}
	}
	if json.Unmarshal(r.Result, &ref) != nil || json.Unmarshal(r.TaskSnapshot, &input) != nil || input.Metadata.RunID != r.ID || input.Metadata.TaskID != r.TaskID {
		return nil, errors.New("执行快照与实例不匹配")
	}
	env, err := c.WorkerEnv(ref.Model, input.Capabilities.Browser.Enabled)
	if err != nil {
		return nil, err
	}
	selected, err := c.SelectedEnvironment(input.Capabilities.Environment)
	if err != nil {
		return nil, err
	}
	return append(env, selected...), nil
}

func Failure(reason string) store.FinishParams {
	raw, _ := json.Marshal(map[string]string{"status": "failed", "reason": reason})
	return store.FinishParams{Status: "failed", Result: raw}
}

// Container exit alone does not establish success. Check identity, status and confirmed submissions.
func Final(r store.TaskRun, exit int64, raw json.RawMessage) store.FinishParams {
	var summary struct {
		RunID, TaskID uuid.UUID
		Status, Model string
		Records       int64
	}
	var ref struct{ Model string }
	if json.Unmarshal(raw, &summary) != nil || summary.RunID != r.ID || summary.TaskID != r.TaskID ||
		json.Unmarshal(r.Result, &ref) != nil || summary.Model != ref.Model {
		return Failure("Worker 摘要缺失或与执行实例不匹配")
	}
	switch summary.Status {
	case "completed":
		if exit != 0 || summary.Records <= 0 {
			return Failure("Worker 成功摘要与退出码或提交数量不一致")
		}
	case "failed", "cancelled", "timeout":
	default:
		return Failure("Worker 返回未知终态")
	}
	return store.FinishParams{Status: summary.Status, Result: raw}
}
