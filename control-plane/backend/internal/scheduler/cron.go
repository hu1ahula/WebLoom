package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"time"

	platform "crawler/control-plane/internal"
	"crawler/control-plane/internal/run"
	"crawler/control-plane/internal/store"
	"crawler/control-plane/internal/task"
)

// Five-field schedules have minute granularity. Reading the enabled set on each
// boundary also picks up concurrent edits without a second registry to synchronize.
func Cron(ctx context.Context, q *store.Queries, c platform.Config) {
	if !c.Scheduler.CronEnabled {
		return
	}
	for ctx.Err() == nil {
		next := time.Now().Truncate(time.Minute).Add(time.Minute)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
		}
		if time.Since(next) >= time.Minute {
			continue
		}
		op, cancel := context.WithDeadline(ctx, next.Add(time.Minute))
		if err := TriggerDue(op, q, c, next); err != nil && ctx.Err() == nil {
			slog.Warn("读取定时任务失败")
		}
		cancel()
	}
}

func TriggerDue(ctx context.Context, q *store.Queries, c platform.Config, at time.Time) error {
	if !c.Scheduler.CronEnabled {
		return nil
	}
	loc, err := c.Scheduler.Location()
	if err != nil {
		return err
	}
	minute := at.In(loc).Truncate(time.Minute)
	jobs, err := q.ScheduledTasks(ctx)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if job.Cron == nil || job.UpdatedAt.After(minute) {
			continue
		}
		schedule, err := task.Schedule(*job.Cron)
		if err != nil || !schedule.Next(minute.Add(-time.Second)).Equal(minute) {
			continue
		}
		r, err := run.Schedule(ctx, q, c, job)
		switch {
		case errors.Is(err, run.ErrChanged):
			slog.Info("跳过已修改或有未结束执行的定时任务", "taskId", job.ID)
		case err != nil:
			slog.Warn("定时任务入队失败", "taskId", job.ID)
		default:
			slog.Info("定时任务已入队", "taskId", job.ID, "runId", r.ID)
		}
	}
	return nil
}
