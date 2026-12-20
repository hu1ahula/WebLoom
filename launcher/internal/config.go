// Package launcher distributes one local configuration to independent services.
package launcher

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Target string

const (
	All          Target = "all"
	ControlPlane Target = "control-plane"
	DataSink     Target = "data-sink"
	Migrate      Target = "migrate"
)

func SelectTarget(control, sink, migrate, check bool) (Target, error) {
	switch {
	case control && sink || migrate && (check || control || sink):
		return "", errors.New("ControlPlane、DataSink、Migrate 互斥，Migrate 不能与 Check 并用")
	case migrate:
		return Migrate, nil
	case control:
		return ControlPlane, nil
	case sink:
		return DataSink, nil
	default:
		return All, nil
	}
}

type database struct {
	Host           string    `json:"host"`
	Port           uint16    `json:"port"`
	Name           string    `json:"name"`
	User           string    `json:"user"`
	Password       reference `json:"-"`
	SSLMode        string    `json:"sslmode"`
	MaxConnections int32     `yaml:"maxConnections" json:"maxConnections"`
}

type model struct {
	ID      string
	BaseURL string    `yaml:"baseURL"`
	APIKey  reference `yaml:"apiKey"`
}

type consumer struct {
	Database struct {
		User           *string
		Password       reference
		MaxConnections *int32 `yaml:"maxConnections"`
	}
	GroupID         string `yaml:"groupId"`
	DeadLetterTopic string `yaml:"deadLetterTopic"`
	MaxFetchBytes   *int32 `yaml:"maxFetchBytes"`
	// Pointers preserve the service's defaults for omitted settings.
	StartupTimeout          *string `yaml:"startupTimeout"`
	ShutdownTimeout         *string `yaml:"shutdownTimeout"`
	MaxConcurrentPartitions *int    `yaml:"maxConcurrentPartitions"`
	MaxInFlightBatches      *int    `yaml:"maxInFlightBatches"`
	RetryInitial            *string `yaml:"retryInitial"`
	RetryMax                *string `yaml:"retryMax"`
}

type authConfig struct {
	Enabled    bool
	Username   string
	Password   reference
	SessionTTL string `yaml:"sessionTTL"`
}

type config struct {
	Database database
	Kafka    struct {
		Brokers []string
		Topic   string
	}
	Browser struct {
		CDPEndpoint reference `yaml:"cdpEndpoint"`
	}
	Models       []model
	ControlPlane struct {
		Auth   authConfig
		Skills struct {
			Edit     *int64 `yaml:"maxEditSizeMB" json:"maxEditSizeMB,omitempty"`
			File     *int64 `yaml:"maxFileSizeMB" json:"maxFileSizeMB,omitempty"`
			Total    *int64 `yaml:"maxTotalSizeMB" json:"maxTotalSizeMB,omitempty"`
			Assembly *int64 `yaml:"maxAssemblySizeMB" json:"maxAssemblySizeMB,omitempty"`
		}
		Listen    string
		RunsDir   string `yaml:"runsDir"`
		Scheduler struct {
			CronEnabled    bool `yaml:"cronEnabled"`
			Timezone       string
			MaxConcurrency int    `yaml:"maxConcurrency"`
			PollInterval   string `yaml:"pollInterval"`
		}
	} `yaml:"controlPlane"`
	Worker struct {
		Environment       []workerVariable
		Image             string
		Network           string
		CPU               float64
		MemoryMB          int64  `yaml:"memoryMB"`
		RecordSink        string `yaml:"recordSink"`
		KafkaLoopbackHost string `yaml:"kafkaLoopbackHost"`
	}
	DataSink consumer `yaml:"dataSink"`
}

// Load never searches parent directories or a service's working directory.
func Load(root, path string, target Target, check bool) (Plan, error) {
	template := strings.EqualFold(filepath.Base(path), "config.example.yaml")
	if template && !check {
		return Plan{}, errors.New("示例仅供 -Check，请复制为 config/config.yaml 再运行")
	}
	if target == Migrate && check {
		return Plan{}, errors.New("迁移不能与检查并用")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Plan{}, errors.New("无法读取统一配置，请按 docs/operations.md 准备 config/config.yaml")
	}
	var cfg config
	cfg.ControlPlane.Auth = authConfig{Enabled: true, Username: "admin", Password: "ADMIN_PASSWORD", SessionTTL: "168h"}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if dec.Decode(&cfg) != nil || dec.Decode(new(any)) != io.EOF {
		// YAML errors can contain literal credentials. Never forward the decoder error.
		return Plan{}, errors.New("统一配置字段、类型或凭证引用错误；请对照 config/config.example.yaml，旧 server/docker/recordSink/credentials 需迁移，密码、模型 Key 和 CDP 地址仅接受 ${NAME}")
	}
	if err = cfg.validate(target); err != nil {
		return Plan{}, err
	}
	if target == ControlPlane || target == All {
		dir := cfg.ControlPlane.RunsDir
		if dir == "" {
			return Plan{}, errors.New("缺少 controlPlane.runsDir")
		}
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(root, dir)
		}
		cfg.ControlPlane.RunsDir, err = filepath.Abs(dir)
		if err != nil {
			return Plan{}, errors.New("controlPlane.runsDir 路径无效")
		}
	}
	secrets, err := loadSecrets(filepath.Join(filepath.Dir(path), ".env"), template)
	if err != nil {
		return Plan{}, err
	}
	return cfg.distribute(target, secrets)
}

func (c config) validate(target Target) error {
	mode := c.Worker.RecordSink
	switch target {
	case All, ControlPlane:
		if mode != "local" && mode != "kafka" {
			return errors.New("worker.recordSink 必须显式选择 local 或 kafka")
		}
	case DataSink:
		if mode != "" && mode != "kafka" {
			return errors.New("单独启动 Data Sink 时 worker.recordSink 不能为 local 或未知模式")
		}
	case Migrate:
	default:
		return errors.New("未知启动方式")
	}
	// Only credential fields may refer to environment variables.
	w, cp, s := c.Worker, c.ControlPlane, c.DataSink
	values := []string{c.Database.Host, c.Database.Name, c.Database.User, c.Database.SSLMode, c.Kafka.Topic, cp.Listen, cp.RunsDir, cp.Scheduler.Timezone, cp.Scheduler.PollInterval, w.Image, w.Network, w.KafkaLoopbackHost, s.GroupID, s.DeadLetterTopic}
	values = append(values, cp.Auth.Username, cp.Auth.SessionTTL)
	refs := []reference{c.Database.Password, s.Database.Password, c.Browser.CDPEndpoint}
	for _, m := range c.Models {
		values = append(values, m.ID, m.BaseURL)
		refs = append(refs, m.APIKey)
	}
	for _, variable := range w.Environment {
		values = append(values, variable.Name, variable.Description)
		if ref := variable.source(); ref != "" {
			if strings.EqualFold(string(ref), string(c.Database.Password)) || strings.EqualFold(string(ref), string(s.Database.Password)) {
				return errors.New("Worker 环境变量不能引用数据库密码")
			}
			refs = append(refs, ref)
		}
	}
	for _, ref := range refs {
		if ref != "" && strings.EqualFold(string(ref), string(cp.Auth.Password)) {
			return errors.New("管理员密码必须使用独立的变量，不能复用数据库、模型、浏览器或 Worker 环境变量的凭证引用")
		}
	}
	for _, v := range []*string{s.Database.User, s.StartupTimeout, s.ShutdownTimeout, s.RetryInitial, s.RetryMax} {
		if v != nil {
			values = append(values, *v)
		}
	}
	for _, v := range append(values, c.Kafka.Brokers...) {
		if strings.Contains(v, "${") || strings.Contains(v, "$(") {
			return errors.New("仅密码、模型 Key、CDP 地址和 worker.environment 的 value 允许变量引用")
		}
	}
	return nil
}

func timeout(name string, v *string, fallback time.Duration) (time.Duration, error) {
	if v == nil {
		return fallback, nil
	}
	d, err := time.ParseDuration(*v)
	if err != nil || d <= 0 || d > time.Duration(1<<63-1)-5*time.Second {
		return 0, errors.New("dataSink." + name + " 必须为有效正时长")
	}
	return d, nil
}
