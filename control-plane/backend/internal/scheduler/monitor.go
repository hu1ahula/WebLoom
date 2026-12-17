package scheduler

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"crawler/control-plane/internal/run"
	"crawler/control-plane/internal/store"
)

// Follow stdout until run.end or container exit. A reconnect replays retained
// Docker logs; the journal's sequence waterline makes delivery idempotent.
func (s *Scheduler) follow(ctx context.Context, r store.TaskRun, id string, started *atomic.Pointer[time.Time], exited <-chan struct{}) {
	j, err := s.Events.Open(r)
	if err != nil {
		slog.Warn("无法打开事件归档", "runId", r.ID)
		return
	}
	defer j.Close()
	started.Store(j.StartedAt())
	ended := false
	finalReplay := false
	for ctx.Err() == nil {
		stdout := &run.Lines{Consume: func(line []byte) error {
			kind, err := j.Append(line)
			if kind == "run.start" {
				started.Store(j.StartedAt())
			}
			if kind == "run.end" {
				ended = true
			}
			return err
		}}
		// Never interpret stderr as events or echo arbitrary diagnostic content.
		err = s.Docker.Logs(ctx, id, stdout, io.Discard)
		if ended || finalReplay || ctx.Err() != nil {
			return
		}
		if err != nil {
			slog.Warn("事件流中断", "runId", r.ID)
		}
		select {
		case <-ctx.Done():
			return
		case <-exited:
			// Last replay closes a disconnect gap even if Wait won the race.
			finalReplay = true
		case <-time.After(time.Second):
		}
	}
}

func deadline(r store.TaskRun, start time.Time) time.Time {
	var doc struct {
		Limits struct {
			Seconds *int `json:"timeoutSeconds"`
		} `json:"limits"`
	}
	json.Unmarshal(r.TaskSnapshot, &doc)
	seconds := 300
	if doc.Limits.Seconds != nil {
		seconds = *doc.Limits.Seconds
	}
	if seconds == 0 {
		return time.Time{}
	}
	// Give the Worker's own timeout time to drain Pi and write its final result.
	return start.Add(time.Duration(seconds)*time.Second + 15*time.Second)
}

type exitInfo struct {
	Code    int64
	OOM     bool
	Timeout bool
}

func (s *Scheduler) monitor(ctx context.Context, r store.TaskRun, id string, start time.Time) bool {
	watch, cancel := context.WithCancel(ctx)
	var started atomic.Pointer[time.Time]
	exited := make(chan struct{})
	logsDone := make(chan struct{})
	go func() { defer close(logsDone); s.follow(watch, r, id, &started, exited) }()
	defer func() { cancel(); <-logsDone }()
	type waitResult struct {
		code int64
		err  error
	}
	wait := make(chan waitResult, 1)
	go func() { code, err := s.Docker.Wait(watch, id); wait <- waitResult{code, err} }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	until := deadline(r, start)
	var exit exitInfo
	marked := r.Status == "running" || r.Status == "cancelling"
	stopping := r.Status == "cancelling"
	mark := func() {
		if at := started.Load(); !marked && at != nil {
			op, release := context.WithTimeout(ctx, 3*time.Second)
			_, err := s.Queue.MarkRunning(op, store.MarkRunningParams{ID: r.ID, EventTime: *at})
			release()
			marked = err == nil
		}
	}
	// Wait streams are long-lived. Inspect periodically, also covering a lost
	// wait response; an unreachable Engine is never evidence of a dead Worker.
	check := time.Now().Add(15 * time.Second)
	for {
		select {
		case <-ctx.Done():
			return false
		case w := <-wait:
			if w.err == nil {
				exit.Code = w.code
				goto finished
			}
			check = time.Time{}
		case <-ticker.C:
		}
		mark()
		if !stopping {
			op, release := context.WithTimeout(ctx, 3*time.Second)
			status, err := s.Queue.RunStatus(op, r.ID)
			release()
			if err == nil && status == "cancelling" {
				stopping = true
			}
		}
		overdue := !until.IsZero() && time.Now().After(until)
		if stopping || overdue || time.Now().After(check) {
			op, release := context.WithTimeout(ctx, 5*time.Second)
			state, err := s.Docker.Inspect(op, id)
			release()
			if err != nil {
				return false
			}
			if state.Status == "exited" || state.Status == "dead" {
				exit.Code = int64(state.ExitCode)
				exit.OOM = state.OOMKilled
				break
			}
			if stopping || overdue {
				exit.Timeout = overdue && !stopping
				op, release = context.WithTimeout(ctx, 20*time.Second)
				err = s.Docker.Stop(op, id)
				release()
				if err != nil {
					return false
				}
			}
			check = time.Now().Add(5 * time.Second)
		}
	}
finished:
	close(exited)
	select {
	case <-logsDone:
	case <-time.After(3 * time.Second):
	case <-ctx.Done():
		return false
	}
	cancel()
	<-logsDone
	mark()
	if exit.Code != 0 {
		op, release := context.WithTimeout(ctx, 5*time.Second)
		if st, err := s.Docker.Inspect(op, id); err == nil {
			exit.OOM = st.OOMKilled
		}
		release()
	}
	var raw []byte
	var err error
	for i := 0; i < 3; i++ {
		op, release := context.WithTimeout(ctx, 5*time.Minute)
		raw, err = s.Docker.Collect(op, id, r.ID)
		release()
		if err == nil {
			break
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(time.Second):
		}
	}
	if err != nil {
		return s.finish(ctx, r, run.Failure("无法取回完整运行产物，容器已保留供检查"))
	}
	dir := filepath.Join(s.Config.Docker.RunsDir, r.ID.String())
	stamp, _ := json.Marshal(exit)
	marker := filepath.Join(dir, ".collected")
	if err = os.WriteFile(marker+".tmp", stamp, 0600); err != nil {
		return false
	}
	if err = os.Rename(marker+".tmp", marker); err != nil {
		return false
	}
	if !s.finish(ctx, r, outcome(r, raw, exit)) {
		return false
	}
	s.remove(context.WithoutCancel(ctx), id)
	return true
}

func outcome(r store.TaskRun, raw []byte, exit exitInfo) store.FinishParams {
	p := run.Final(r, exit.Code, raw)
	if exit.Timeout || exit.OOM {
		var summary map[string]any
		json.Unmarshal(p.Result, &summary)
		p.Status = "timeout"
		summary["reason"] = "平台执行超时"
		if exit.OOM {
			p.Status = "failed"
			summary["reason"] = "Worker 内存不足 (OOM)"
		}
		summary["status"] = p.Status
		p.Result, _ = json.Marshal(summary)
	}
	return p
}
func (s *Scheduler) restoreResult(ctx context.Context, r store.TaskRun) bool {
	dir := filepath.Join(s.Config.Docker.RunsDir, r.ID.String())
	stamp, err := os.ReadFile(filepath.Join(dir, ".collected"))
	var exit exitInfo
	if err != nil || json.Unmarshal(stamp, &exit) != nil {
		return s.finish(ctx, r, run.Failure("归档退出信息缺失"))
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "result.json"))
	return s.finish(ctx, r, outcome(r, raw, exit))
}
