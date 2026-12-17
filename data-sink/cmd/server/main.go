package main

import (
	"context"
	"flag"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	sink "crawler/data-sink/internal"
)

func main() {
	path := flag.String("config", "config.yaml", "YAML 配置文件路径")
	check := flag.Bool("check", false, "离线检查配置后退出，不连接 PostgreSQL 或 Kafka")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := start(*path, *check); err != nil {
		slog.Error("Data Sink 退出", "error", err)
		os.Exit(1)
	}
}

func start(path string, check bool) error {
	cfg, err := sink.LoadConfig(path)
	if err != nil {
		return err
	}
	if check {
		if _, err := cfg.Database.PoolConfig(); err != nil {
			return err
		}
		slog.Info("离线配置检查通过，未连接 PostgreSQL 或 Kafka")
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if path == "-" {
		go func() { _, _ = io.Copy(io.Discard, os.Stdin); stop() }()
	}
	return sink.Run(ctx, cfg)
}
