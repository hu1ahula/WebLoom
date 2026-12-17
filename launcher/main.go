package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	launcher "crawler/launcher/internal"
)

func main() {
	root := flag.String("root", ".", "工作区目录")
	config := flag.String("config", "", "统一配置文件，默认 config/config.yaml")
	check := flag.Bool("check", false, "仅编译和离线校验，不启动服务")
	cp := flag.Bool("control-plane", false, "仅控制平台")
	ds := flag.Bool("data-sink", false, "仅消费端")
	migrate := flag.Bool("migrate", false, "显式执行数据库迁移后退出")
	flag.Parse()
	target, err := launcher.SelectTarget(*cp, *ds, *migrate, *check)
	if flag.NArg() != 0 || err != nil {
		if err != nil {
			slog.Error(err.Error())
		}
		flag.Usage()
		os.Exit(2)
	}
	if *config == "" {
		*config = filepath.Join(*root, "config", "config.yaml")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := start(ctx, *root, *config, target, *check); err != nil {
		slog.Error("平台启动程序退出", "error", err)
		os.Exit(1)
	}
}

func start(ctx context.Context, root, path string, target launcher.Target, check bool) error {
	plan, err := launcher.Load(root, path, target, check)
	if err != nil {
		return err
	}
	if plan.Template {
		slog.Info("模板检查：仅校验结构，不读取 .env 或解析实际凭证")
	}
	for _, msg := range plan.Diagnostics {
		slog.Info(msg)
	}
	temp, err := os.MkdirTemp("", "crawler-services-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	build := func(name, dir string, input []byte) (*launcher.Service, error) {
		if input == nil {
			return nil, nil
		}
		binary := filepath.Join(temp, name)
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
		service := &launcher.Service{Name: name, Dir: filepath.Join(root, dir), Binary: binary, Input: input, Exclude: plan.Exclude}
		cmd := exec.CommandContext(ctx, "go", "build", "-o", binary, "./cmd/server")
		cmd.Dir = service.Dir
		cmd.Env = launcher.ChildEnv(plan.Exclude)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("编译 %s 失败: %w", name, err)
		}
		if target == launcher.Migrate {
			return service, nil
		}
		return service, service.Check()
	}
	cp, err := build("control-plane", "control-plane/backend", plan.Control)
	if err != nil {
		return err
	}
	if target == launcher.Migrate {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return cp.Migrate()
	}
	sink, err := build("data-sink", "data-sink", plan.Sink)
	if err != nil {
		return err
	}
	slog.Info("服务配置", "mode", plan.Mode, "controlPlane", cp != nil, "dataSink", sink != nil)
	if check || ctx.Err() != nil {
		return nil
	}
	if cp != nil {
		// Refuse duplicate startup before a new consumer joins the group.
		listener, err := net.Listen("tcp", plan.Listen)
		if err != nil {
			return fmt.Errorf("控制平台端口不可用，请先停止已有服务: %w", err)
		}
		listener.Close()
	}
	slog.Info("按 Ctrl+C 停止本次启动的服务")
	return launcher.Supervise(ctx, cp, sink, plan.Startup, plan.Shutdown)
}
