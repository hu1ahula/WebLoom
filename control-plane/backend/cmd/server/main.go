package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	platform "crawler/control-plane/internal"
	"crawler/control-plane/internal/api"
	"crawler/control-plane/internal/executor"
	"crawler/control-plane/internal/run"
	"crawler/control-plane/internal/scheduler"
	"crawler/control-plane/internal/skill"
	"crawler/control-plane/internal/store"
	"sync"
)

func main() {
	if err := start(); err != nil {
		slog.Error("Control Plane 退出", "error", err)
		os.Exit(1)
	}
}

func start() error {
	filename := flag.String("config", "config.yaml", "YAML 配置文件")
	migrate := flag.Bool("migrate", false, "只执行数据库迁移并退出")
	check := flag.Bool("check", false, "只校验服务配置，不连接数据库和 Docker")
	flag.Parse()
	if *check && *migrate {
		return errors.New("-check 与 -migrate 不能同时使用")
	}
	c, err := platform.LoadConfig(*filename)
	if err != nil {
		return err
	}
	if !*migrate {
		if err = c.ValidateServer(); err != nil {
			return err
		}
		if *filename != "-" {
			source, target := c.CDPDiagnostic()
			slog.Info("Worker CDP 配置", "来源", source, "目标", target)
		}
	}
	if *check {
		slog.Info("配置校验通过")
		return nil
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if *filename == "-" && !*migrate {
		go func() { _, _ = io.Copy(io.Discard, os.Stdin); cancel() }()
	}
	db, err := platform.OpenDB(ctx, c.Database)
	if err != nil {
		return err
	}
	defer db.Close()
	if *migrate {
		if err = platform.Migrate(ctx, db); err != nil {
			return err
		}
		slog.Info("迁移完成")
		return nil
	}
	if err = platform.CheckSchema(ctx, db); err != nil {
		return err
	}
	setup, release := context.WithTimeout(ctx, 15*time.Second)
	docker, err := executor.New(setup, c.Docker)
	release()
	if err != nil {
		return err
	}
	defer docker.Close()
	if err = os.MkdirAll(c.Docker.RunsDir, 0700); err != nil {
		return err
	}
	c.Library, err = skill.OpenBackend(*filename, c.Docker.RunsDir, c.Skills)
	if err != nil {
		return err
	}
	defer c.Library.Close()
	q := store.New(db)
	events := run.NewEvents(c)
	srv := http.Server{
		BaseContext:       func(net.Listener) context.Context { return ctx },
		Handler:           api.WithEvents(c, q, events, db.Ping, docker.Ping),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second,
		WriteTimeout: 25 * time.Second, IdleTimeout: 60 * time.Second,
	}
	l, err := net.Listen("tcp", c.Server.Listen)
	if err != nil {
		return err
	}
	jobs := scheduler.Scheduler{Config: c, Queue: q, Docker: docker, Events: events}
	var background sync.WaitGroup
	background.Go(func() { jobs.Serve(ctx) })
	background.Go(func() { scheduler.Cron(ctx, q, c) })
	stopped := make(chan error, 1)
	go func() { stopped <- srv.Serve(l) }()
	slog.Info("Control Plane 正在运行", "listen", l.Addr().String())
	select {
	case <-ctx.Done():
	case err = <-stopped:
		cancel()
	}
	slog.Info("停止调度和监控，运行中的 Worker 将在下次启动时接管")
	shutdown, done := context.WithTimeout(context.Background(), 20*time.Second)
	defer done()
	if e := srv.Shutdown(shutdown); e != nil {
		srv.Close()
		err = e
	}
	background.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
