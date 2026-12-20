package executor

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	platform "crawler/control-plane/internal"
	"github.com/google/uuid"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

type Spec struct {
	RunID  uuid.UUID
	Task   []byte
	Skills []byte // optional TAR, relative to /app/skills
	Env    []string
}

type Docker struct {
	cli *client.Client
	cfg platform.Docker
}

func New(ctx context.Context, c platform.Docker) (*Docker, error) {
	cli, err := client.New(client.FromEnv)
	if err != nil {
		return nil, errors.New("Docker 客户端初始化失败")
	}
	d := &Docker{cli, c}
	if err = d.Ping(ctx); err != nil {
		cli.Close()
		return nil, errors.New("无法连接 Docker Engine")
	}
	if _, err = cli.ImageInspect(ctx, c.Image); err != nil {
		cli.Close()
		return nil, errors.New("请检查本机 Worker 镜像")
	}
	return d, nil
}
func (d *Docker) Close() error { return d.cli.Close() }
func (d *Docker) Ping(ctx context.Context) error {
	_, err := d.cli.Ping(ctx, client.PingOptions{})
	return err
}

// Create returns the allocated ID even if the following archive upload fails, so the caller can clean up.
func (d *Docker) Create(ctx context.Context, s Spec) (string, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: "task.json", Mode: 0444, Size: int64(len(s.Task))}); err != nil {
		return "", err
	}
	if _, err := tw.Write(s.Task); err != nil {
		return "", err
	}
	if err := tw.Close(); err != nil {
		return "", err
	}
	res, err := d.cli.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: "crawl-" + s.RunID.String(),
		Config: &container.Config{
			Image: d.cfg.Image, Env: s.Env,
			Labels: map[string]string{"crawler.runId": s.RunID.String()},
		},
		HostConfig: &container.HostConfig{
			NetworkMode: container.NetworkMode(d.cfg.Network),
			SecurityOpt: []string{"no-new-privileges=true"},
			Resources:   container.Resources{NanoCPUs: int64(d.cfg.CPU * 1e9), Memory: d.cfg.MemoryMB << 20},
		},
	})
	if err != nil {
		return "", err
	}
	_, err = d.cli.CopyToContainer(ctx, res.ID, client.CopyToContainerOptions{DestinationPath: "/input", Content: &buf})
	if err == nil && len(s.Skills) > 0 {
		_, err = d.cli.CopyToContainer(ctx, res.ID, client.CopyToContainerOptions{DestinationPath: "/app/skills", Content: bytes.NewReader(s.Skills)})
	}
	return res.ID, err
}
func (d *Docker) Start(ctx context.Context, id string) error {
	_, err := d.cli.ContainerStart(ctx, id, client.ContainerStartOptions{})
	return err
}
func (d *Docker) Inspect(ctx context.Context, id string) (*container.State, error) {
	r, err := d.cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return nil, err
	}
	if r.Container.State == nil {
		return nil, errors.New("容器缺少状态")
	}
	return r.Container.State, nil
}

type Worker struct {
	ID    string
	State string
}

// Use immutable IDs for subsequent operations. Never adopt an arbitrary container by name alone.
func (d *Docker) Workers(ctx context.Context) (map[uuid.UUID]Worker, error) {
	list, err := d.cli.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: client.Filters{}.Add("label", "crawler.runId")})
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]Worker{}
	for _, item := range list.Items {
		id, err := uuid.Parse(item.Labels["crawler.runId"])
		if err != nil || !slices.Contains(item.Names, "/crawl-"+id.String()) {
			continue
		}
		out[id] = Worker{ID: item.ID, State: string(item.State)}
	}
	return out, nil
}
func (d *Docker) Stop(ctx context.Context, id string) error {
	grace := 10
	_, err := d.cli.ContainerStop(ctx, id, client.ContainerStopOptions{Signal: "SIGTERM", Timeout: &grace})
	return err
}
func (d *Docker) Remove(ctx context.Context, id string) error {
	_, err := d.cli.ContainerRemove(ctx, id, client.ContainerRemoveOptions{RemoveVolumes: true})
	return err
}
func (d *Docker) Logs(ctx context.Context, id string, stdout, stderr io.Writer) error {
	logs, err := d.cli.ContainerLogs(ctx, id, client.ContainerLogsOptions{ShowStdout: true, ShowStderr: true, Follow: true})
	if err != nil {
		return err
	}
	defer logs.Close()
	_, err = stdcopy.StdCopy(stdout, stderr, logs)
	return err
}
func (d *Docker) Wait(ctx context.Context, id string) (int64, error) {
	w := d.cli.ContainerWait(ctx, id, client.ContainerWaitOptions{})
	select {
	case <-ctx.Done():
		return -1, ctx.Err()
	case err := <-w.Error:
		// A disconnected wait stream can race a normal container exit.
		if state, inspectErr := d.Inspect(ctx, id); inspectErr == nil && state != nil && state.Status == "exited" {
			return int64(state.ExitCode), nil
		}
		return -1, err
	case result := <-w.Result:
		if result.Error != nil {
			return -1, errors.New("Docker wait 返回异常")
		}
		return result.StatusCode, nil
	}
}

// Collect streams session and record files to disk. Only the small result summary goes into memory.
func (d *Docker) Collect(ctx context.Context, id string, runID uuid.UUID) ([]byte, error) {
	res, err := d.cli.CopyFromContainer(ctx, id, client.CopyFromContainerOptions{SourcePath: "/app/runs"})
	if err != nil {
		return nil, err
	}
	defer res.Content.Close()
	dir := filepath.Join(d.cfg.RunsDir, runID.String())
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	// Never publish a partially transferred archive. On recovery, accept only identical files.
	stage, err := os.MkdirTemp(dir, ".collect-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	raw, err := ExtractOutputs(res.Content, stage)
	if err != nil {
		return nil, err
	}
	err = filepath.WalkDir(stage, func(src string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(stage, src)
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, name)
		if entry.IsDir() {
			if st, e := os.Lstat(dst); e == nil && !st.IsDir() {
				return errors.New("归档目录异常")
			}
			return os.MkdirAll(dst, 0700)
		}
		if name == "result.json" {
			return nil
		}
		return publish(src, dst)
	})
	if err != nil {
		return nil, err
	}
	if raw != nil {
		err = publish(filepath.Join(stage, "result.json"), filepath.Join(dir, "result.json"))
	}
	return raw, err
}

func publish(src, dst string) error {
	info, err := os.Lstat(dst)
	if os.IsNotExist(err) {
		return os.Rename(src, dst)
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("归档文件异常")
	}
	digest := func(name string) ([]byte, error) {
		f, err := os.Open(name)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		h := sha256.New()
		_, err = io.Copy(h, f)
		return h.Sum(nil), err
	}
	a, err := digest(src)
	if err != nil {
		return err
	}
	b, err := digest(dst)
	if err != nil {
		return err
	}
	if !bytes.Equal(a, b) {
		return errors.New("已有归档与容器内容不一致")
	}
	return nil
}

// ExtractOutputs saves the allowed files from a Worker tar stream and returns result.json.
func ExtractOutputs(src io.Reader, dir string) ([]byte, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	tr := tar.NewReader(src)
	attempt := ""
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeDir {
			continue
		}
		if h.Typeflag != tar.TypeReg || strings.ContainsAny(h.Name, `\:`) {
			return nil, errors.New("非法产物文件类型或路径")
		}
		// Worker creates one random run directory. Never extract scratch directories or links.
		parts := strings.Split(h.Name, "/")
		if len(parts) < 3 || parts[0] != "runs" || parts[1] == "" || parts[1] == ".." || parts[1] == "." {
			return nil, errors.New("运行目录不符合约定")
		}
		if attempt != "" && attempt != parts[1] {
			return nil, errors.New("容器包含多个运行目录")
		}
		attempt = parts[1]
		name := strings.Join(parts[2:], "/")
		switch name {
		case "result.json":
			if h.Size > 1<<20 {
				return nil, errors.New("执行摘要超过 1 MiB")
			}
		case "task.json", "session.jsonl", "records.jsonl":
		default:
			if len(parts) != 4 || parts[2] != "artifacts" {
				continue
			}
			if err = root.MkdirAll("artifacts", 0700); err != nil {
				return nil, err
			}
		}
		if !filepath.IsLocal(name) {
			return nil, errors.New("非法产物路径")
		}
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return nil, err
		}
		_, err = io.Copy(f, tr)
		closeErr := f.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
	}
	raw, err := root.ReadFile("result.json")
	if os.IsNotExist(err) {
		return nil, nil
	} // A forcibly stopped container can still have partial records.
	return raw, err
}
