package scheduler

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"crawler/control-plane/internal/executor"
	"crawler/control-plane/internal/run"
	"crawler/control-plane/internal/store"
	"github.com/google/uuid"
)

func (s *Scheduler) reconcile(ctx context.Context, active map[uuid.UUID]bool, launch func(store.TaskRun, func() bool)) bool {
	op, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	rows, err := s.Queue.ActiveRuns(op)
	if err != nil {
		slog.Warn("无法核对活动执行")
		return false
	}
	workers, err := s.Docker.Workers(op)
	if err != nil {
		slog.Warn("Docker 暂不可用，暂停领取")
		return false
	}
	for _, r := range rows {
		w, found := workers[r.ID]
		delete(workers, r.ID)
		if active[r.ID] {
			continue
		}
		// Requeue synchronously: ClaimNext may immediately return this very ID.
		if r.ContainerID == nil {
			if !s.resume(ctx, r, w, found) {
				return false
			}
			continue
		}
		launch(r, func() bool { return s.resume(ctx, r, w, found) })
	}
	for key, w := range workers {
		if active[key] {
			continue
		}
		r, err := s.Queue.GetRun(op, key)
		if err != nil || r.ContainerID == nil || *r.ContainerID != w.ID || r.FinishedAt == nil {
			slog.Warn("未匹配的容器，保留供检查", "runId", key)
			continue
		}
		if w.State == "created" || (w.State == "exited" && s.archived(r)) {
			s.remove(op, w.ID)
		}
	}
	return true
}

func (s *Scheduler) archived(r store.TaskRun) bool {
	_, err := os.Stat(filepath.Join(s.Config.Docker.RunsDir, r.ID.String(), ".collected"))
	return err == nil
}

func (s *Scheduler) resume(ctx context.Context, r store.TaskRun, w executor.Worker, found bool) bool {
	op, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if r.ContainerID == nil {
		// Start is strictly after AttachContainer. Without that commit the archive may be incomplete.
		if found && (w.State != "created" || !s.remove(op, w.ID)) {
			slog.Warn("未关联容器状态异常，禁止重放", "runId", r.ID)
			return false
		}
		if r.Status == "cancelling" {
			return s.finish(ctx, r, run.Failure("启动期间取消"))
		}
		if r.Status != "starting" {
			return s.finish(ctx, r, run.Failure("缺少容器关联"))
		}
		n, err := s.Queue.RequeueUnattached(op, r.ID)
		return err == nil && n == 1
	}
	if s.archived(r) && (!found || *r.ContainerID == w.ID && w.State == "exited") {
		if !s.restoreResult(ctx, r) {
			return false
		}
		if found {
			s.remove(context.WithoutCancel(ctx), w.ID)
		}
		return true
	}
	if !found || *r.ContainerID != w.ID {
		return s.finish(ctx, r, run.Failure("找不到匹配的 Worker 容器，未自动重跑"))
	}
	state, err := s.Docker.Inspect(op, w.ID)
	if err != nil {
		return false
	}
	switch state.Status {
	case "created":
		if r.Status == "running" {
			return s.discard(ctx, r, w.ID, "容器状态与执行记录不匹配")
		}
		return s.start(ctx, r, w.ID)
	case "exited", "dead", "running", "paused", "restarting":
		start, err := time.Parse(time.RFC3339Nano, state.StartedAt)
		if err != nil || start.IsZero() {
			start = time.Now()
			if r.StartedAt != nil {
				start = *r.StartedAt
			}
		}
		return s.monitor(ctx, r, w.ID, start)
	default:
		return false
	}
}
