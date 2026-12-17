package launcher

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Commands are prepared once and started directly, without intermediate shells
// or `go run` processes. The only child processes stopped here are our own.
type Service struct {
	Name    string
	Dir     string
	Binary  string
	Input   []byte
	Exclude []string
}

// ChildEnv also applies to go build and opt-in integration test processes.
func ChildEnv(exclude []string) []string {
	env := []string{}
outer:
	for _, pair := range os.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		// Also keep unrelated provider credentials out of managed processes,
		// even when the selected YAML has no corresponding model or browser.
		upper := strings.ToUpper(key)
		if upper == "PGPASSWORD" || strings.HasSuffix(upper, "_PASSWORD") || strings.HasSuffix(upper, "_API_KEY") ||
			strings.HasSuffix(upper, "_TOKEN") || strings.HasSuffix(upper, "_CDP_ENDPOINT") || strings.HasSuffix(upper, "_SECRET") {
			continue
		}
		for _, blocked := range exclude {
			if blocked != "" && strings.EqualFold(key, blocked) {
				continue outer
			}
		}
		env = append(env, pair)
	}
	return env
}

func (s Service) command(flags ...string) *exec.Cmd {
	cmd := exec.Command(s.Binary, append([]string{"-config", "-"}, flags...)...)
	cmd.Dir = s.Dir
	cmd.Stderr = os.Stderr
	cmd.Stdout = os.Stdout
	cmd.Env = ChildEnv(s.Exclude)
	return cmd
}

// A migration is a one-shot command. Do not start the scheduler or probe ports.
func (s Service) Migrate() error {
	cmd := s.command("-migrate")
	cmd.Stdin = bytes.NewReader(s.Input)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("数据库迁移失败: %w", err)
	}
	return nil
}

func (s Service) Check() error {
	cmd := s.command("-check")
	cmd.Stdin = bytes.NewReader(s.Input)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s 配置检查失败: %w", s.Name, err)
	}
	return nil
}

type child struct {
	cmd    *exec.Cmd
	pipe   io.WriteCloser
	exited chan struct{}
	err    error
}

// Relay the sink's JSON log, but only accept its explicit readiness event.
func relay(r io.Reader, ready chan<- struct{}) {
	reader := bufio.NewReader(r)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			_, _ = os.Stdout.Write(line)
			if ready != nil {
				var event struct {
					Event string `json:"event"`
				}
				if json.Unmarshal(line, &event) == nil && event.Event == "sink.ready" {
					close(ready)
					ready = nil
				}
			}
		}
		if err != nil {
			return
		}
	}
}

func (s Service) start(ready chan<- struct{}) (*child, error) {
	cmd := s.command()
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	var logs io.ReadCloser
	if ready != nil {
		cmd.Stdout = nil
		logs, err = cmd.StdoutPipe()
		if err != nil {
			pipe.Close()
			return nil, err
		}
	}
	if err = cmd.Start(); err != nil {
		pipe.Close()
		return nil, fmt.Errorf("%s 启动失败: %w", s.Name, err)
	}
	p := &child{cmd: cmd, pipe: pipe, exited: make(chan struct{})}
	go func() {
		if logs != nil {
			relay(logs, ready)
		}
		p.err = cmd.Wait()
		close(p.exited)
	}()
	if _, err = pipe.Write(s.Input); err != nil {
		pipe.Close()
		p.wait(5 * time.Second)
		return nil, fmt.Errorf("%s 配置传输失败", s.Name)
	}
	slog.Info("已创建进程", "service", s.Name, "pid", cmd.Process.Pid)
	return p, nil
}

func (p *child) wait(timeout time.Duration) {
	select {
	case <-p.exited:
	case <-time.After(timeout):
		slog.Warn("等待退出超时，强制结束子进程", "pid", p.cmd.Process.Pid)
		_ = p.cmd.Process.Kill()
		<-p.exited
	}
}

func unexpected(ctx context.Context, name string, p *child) error {
	if ctx.Err() != nil {
		return nil
	}
	if p.err != nil {
		return fmt.Errorf("%s 异常退出: %w", name, p.err)
	}
	return fmt.Errorf("%s 提前退出", name)
}

// Supervise starts the producer side only after the consumer's dependency checks.
// An unexpected exit stops the peer, rather than leaving a half-running platform.
func Supervise(ctx context.Context, control, sink *Service, startup, shutdown time.Duration) error {
	if ctx.Err() != nil {
		return nil
	}
	if control == nil && sink == nil {
		return errors.New("未选择服务")
	}
	var ds *child
	var sinkExit <-chan struct{}
	if sink != nil {
		ready := make(chan struct{})
		var err error
		ds, err = sink.start(ready)
		if err != nil {
			return err
		}
		sinkExit = ds.exited
		defer func() { ds.pipe.Close(); ds.wait(shutdown + 5*time.Second) }()
		select {
		case <-ctx.Done():
			return nil
		case <-sinkExit:
			return unexpected(ctx, sink.Name, ds)
		case <-time.After(startup + 5*time.Second):
			return errors.New("等待 Data Sink 就绪超时")
		case <-ready:
		}
	}
	if ctx.Err() != nil {
		return nil
	}
	if control == nil {
		select {
		case <-ctx.Done():
			return nil
		case <-sinkExit:
			return unexpected(ctx, sink.Name, ds)
		}
	}
	cp, err := control.start(nil)
	if err != nil {
		return err
	}
	defer func() { cp.pipe.Close(); cp.wait(30 * time.Second) }()
	select {
	case <-ctx.Done():
		return nil
	case <-cp.exited:
		return unexpected(ctx, control.Name, cp)
	case <-sinkExit:
		return unexpected(ctx, sink.Name, ds)
	}
}
