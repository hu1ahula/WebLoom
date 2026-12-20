package scheduler

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"time"

	platform "crawler/control-plane/internal"
	"crawler/control-plane/internal/executor"
	"crawler/control-plane/internal/run"
	"crawler/control-plane/internal/store"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/moby/moby/api/types/container"
)

type Queue interface {
	ClaimNext(context.Context) (store.TaskRun, error)
	AttachContainer(context.Context, store.AttachContainerParams) (int64, error)
	MarkRunning(context.Context, store.MarkRunningParams) (int64, error)
	Finish(context.Context, store.FinishParams) (int64, error)
	ActiveRuns(context.Context) ([]store.TaskRun, error)
	RunStatus(context.Context, uuid.UUID) (string, error)
	RequeueUnattached(context.Context, uuid.UUID) (int64, error)
	GetRun(context.Context, uuid.UUID) (store.TaskRun, error)
}
type Executor interface {
	Create(context.Context, executor.Spec) (string, error)
	Start(context.Context, string) error
	Logs(context.Context, string, io.Writer, io.Writer) error
	Wait(context.Context, string) (int64, error)
	Stop(context.Context, string) error
	Collect(context.Context, string, uuid.UUID) ([]byte, error)
	Remove(context.Context, string) error
	Workers(context.Context) (map[uuid.UUID]executor.Worker, error)
	Inspect(context.Context, string) (*container.State, error)
}
type Scheduler struct {
	Config platform.Config
	Queue  Queue
	Docker Executor
	Events *run.Events
}

// Only this loop owns the active set. Recovered containers count even if the
// operator has since lowered maxConcurrency. No new claims during an uncertain recovery.
func (s *Scheduler) Serve(ctx context.Context) {
	if s.Events == nil {
		s.Events = run.NewEvents(s.Config)
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	active := map[uuid.UUID]bool{}
	type completion struct {
		id       uuid.UUID
		resolved bool
	}
	done := make(chan completion)
	launch := func(r store.TaskRun, work func() bool) {
		active[r.ID] = true
		wg.Go(func() {
			resolved := work()
			select {
			case done <- completion{r.ID, resolved}:
			case <-ctx.Done():
			}
		})
	}
	var next time.Time
	for ctx.Err() == nil {
		if !time.Now().Before(next) {
			if !s.reconcile(ctx, active, launch) {
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Second):
				}
				continue
			}
			next = time.Now().Add(15 * time.Second)
		}
		if ctx.Err() != nil {
			return
		}
		if len(active) < s.Config.Docker.MaxConcurrency {
			op, cancel := context.WithTimeout(ctx, 10*time.Second)
			r, err := s.Queue.ClaimNext(op)
			cancel()
			if err == nil {
				launch(r, func() bool { return s.execute(ctx, r) })
				continue
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				slog.Warn("领取任务失败，重新核对队列")
				next = time.Time{}
			}
		}
		select {
		case <-ctx.Done():
			return
		case result := <-done:
			delete(active, result.id)
			if !result.resolved {
				next = time.Time{}
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Second):
				}
			}
		case <-time.After(min(s.Config.Docker.PollInterval, 15*time.Second)):
		}
	}
}

func (s *Scheduler) execute(ctx context.Context, r store.TaskRun) bool {
	env, err := run.Environment(s.Config, r)
	if err != nil {
		return s.finish(ctx, r, run.Failure(err.Error()))
	}
	setup, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	names, err := run.SkillNames(r)
	if err != nil {
		return s.finish(ctx, r, run.Failure(err.Error()))
	}
	archive, err := s.Config.Library.Pack(setup, names)
	if err != nil {
		return s.finish(ctx, r, run.Failure("装配 Skill 失败："+err.Error()))
	}
	id, err := s.Docker.Create(setup, executor.Spec{RunID: r.ID, Task: r.TaskSnapshot, Env: env, Skills: archive})
	if err != nil {
		if id != "" {
			s.remove(ctx, id)
		}
		return s.finish(ctx, r, run.Failure("创建容器或写入 task.json、Skill 文件失败"))
	}
	// The database may have committed even if the reply was lost.
	n, err := s.Queue.AttachContainer(setup, store.AttachContainerParams{ID: r.ID, ContainerID: &id})
	if err != nil {
		return false
	}
	if n != 1 {
		s.remove(ctx, id)
		return s.finish(ctx, r, run.Failure("容器关联失败"))
	}
	r.ContainerID = &id
	return s.start(ctx, r, id)
}
func (s *Scheduler) start(ctx context.Context, r store.TaskRun, id string) bool {
	op, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	status, err := s.Queue.RunStatus(op, r.ID)
	if err != nil {
		return false
	}
	if status == "cancelling" {
		r.Status = status
		return s.discard(ctx, r, id, "启动期间取消")
	}
	if status != "starting" {
		return false
	}
	if err = s.Docker.Start(op, id); err != nil {
		// A timed out start can actually have succeeded. Don't stop a live Worker or start a second one.
		inspect, release := context.WithTimeout(ctx, 5*time.Second)
		state, e := s.Docker.Inspect(inspect, id)
		release()
		if e != nil {
			return false
		}
		if state.Status == "created" {
			return s.discard(ctx, r, id, "启动 Worker 容器失败")
		}
	}
	cancel()
	slog.Info("Worker 容器已启动", "runId", r.ID)
	return s.monitor(ctx, r, id, time.Now())
}
func (s *Scheduler) discard(ctx context.Context, r store.TaskRun, id, reason string) bool {
	p := run.Failure(reason)
	if r.Status == "cancelling" {
		p.Status = "cancelled"
		p.Result = []byte(`{"status":"cancelled","reason":"用户取消"}`)
	}
	if !s.finish(ctx, r, p) {
		return false
	}
	s.remove(context.WithoutCancel(ctx), id)
	return true
}
func (s *Scheduler) finish(ctx context.Context, r store.TaskRun, p store.FinishParams) bool {
	p.ID = r.ID
	for attempt := 0; attempt < 3 && ctx.Err() == nil; attempt++ {
		op, cancel := context.WithTimeout(ctx, 10*time.Second)
		n, err := s.Queue.Finish(op, p)
		cancel()
		if err == nil {
			return n == 1
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(time.Second):
		}
	}
	slog.Warn("终态尚未确认，将重新核对", "runId", r.ID)
	return false
}
func (s *Scheduler) remove(ctx context.Context, id string) bool {
	op, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if s.Docker.Remove(op, id) != nil {
		slog.Warn("容器未清理", "containerId", id)
		return false
	}
	return true
}
