package launcher

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type Plan struct {
	Control, Sink        []byte
	Listen, Mode         string
	Startup, Shutdown    time.Duration
	Exclude, Diagnostics []string
	Template             bool
}

type object = map[string]any

// One JSON line is accepted by each service's YAML decoder. Keep the pipe
// open after the line for the managed process's lifetime.
func line(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, errors.New("无法编码服务配置")
	}
	return append(b, '\n'), nil
}

type resolvedDB struct {
	database
	Value string `json:"password"`
}

func (c config) distribute(target Target, s *secrets) (Plan, error) {
	p := Plan{Mode: c.Worker.RecordSink, Template: s.template}
	p.Exclude = []string{string(c.ControlPlane.Auth.Password), "CONTROL_DB_PASSWORD", "SINK_DB_PASSWORD", "CRAWL_MODEL_API_KEY", "CRAWL_CDP_ENDPOINT", "DB_PASSWORD", "BROWSER_CDP_ENDPOINT", string(c.Database.Password), string(c.DataSink.Database.Password), string(c.Browser.CDPEndpoint)}
	for _, m := range c.Models {
		p.Exclude = append(p.Exclude, string(m.APIKey))
	}
	for _, v := range c.Worker.Environment {
		p.Exclude = append(p.Exclude, v.Name, string(v.source()))
	}
	// Exclude references even for disabled services. No process inherits the
	// original credential variables in addition to its resolved stdin payload.
	for name := range s.file {
		p.Exclude = append(p.Exclude, name)
	}
	wantSink := target == DataSink || target == All && p.Mode == "kafka"
	if target == DataSink {
		p.Mode = "kafka"
	}
	db := resolvedDB{database: c.Database}
	override := c.DataSink.Database
	var err error
	if target != DataSink || override.Password == "" && override.User == nil {
		db.Value, err = s.resolve("database.password", c.Database.Password, true)
		if err != nil {
			return Plan{}, err
		}
	}
	if target == Migrate {
		p.Control, err = line(object{"database": db})
	} else if target != DataSink {
		p.Listen = c.ControlPlane.Listen
		p.Control, err = c.controlInput(db, s)
	}
	if err != nil {
		return Plan{}, err
	}
	if wantSink {
		if override.User != nil {
			db.User = *override.User
		}
		if override.User != nil || override.Password != "" {
			db.Value, err = s.resolve("dataSink.database.password", override.Password, true)
			if err != nil {
				return Plan{}, err
			}
		}
		if override.MaxConnections != nil {
			db.MaxConnections = *override.MaxConnections
		}
		p.Startup, err = timeout("startupTimeout", c.DataSink.StartupTimeout, 15*time.Second)
		if err != nil {
			return Plan{}, err
		}
		p.Shutdown, err = timeout("shutdownTimeout", c.DataSink.ShutdownTimeout, 20*time.Second)
		if err != nil {
			return Plan{}, err
		}
		p.Sink, err = c.sinkInput(db)
		if err != nil {
			return Plan{}, err
		}
	}
	p.Diagnostics = s.diagnostics
	return p, nil
}

func (c config) controlInput(db resolvedDB, s *secrets) ([]byte, error) {
	cp, w := c.ControlPlane, c.Worker
	environment, err := s.workerEnvironment(w.Environment)
	if err != nil {
		return nil, err
	}
	schedule := cp.Scheduler
	credentials := map[string]string{}
	models := make([]object, 0, len(c.Models))
	for i, m := range c.Models {
		field := fmt.Sprintf("models[%d].apiKey", i)
		if m.APIKey == "" {
			return nil, fmt.Errorf("%s 缺少 ${NAME} 引用", field)
		}
		value, err := s.resolve(field, m.APIKey, false)
		if err != nil {
			return nil, err
		}
		credentials[string(m.APIKey)] = value
		models = append(models, object{"id": m.ID, "baseURL": m.BaseURL, "keyEnv": m.APIKey})
	}
	cdp := c.Browser.CDPEndpoint
	endpoint, err := s.resolve("browser.cdpEndpoint", cdp, false)
	if err != nil {
		return nil, err
	}
	if cdp != "" {
		credentials[string(cdp)] = endpoint
	}
	records := object{"type": w.RecordSink}
	if w.RecordSink == "kafka" {
		records["kafka"] = object{"brokers": c.Kafka.Brokers, "topic": c.Kafka.Topic, "loopbackHost": w.KafkaLoopbackHost}
	}
	auth := object{"enabled": cp.Auth.Enabled}
	if cp.Auth.Enabled {
		password, err := s.resolve("controlPlane.auth.password", cp.Auth.Password, true)
		if err != nil {
			return nil, err
		}
		if s.template {
			password = rand.Text() // Validate the real wire format without reading a secret.
		}
		if len(password) > 72 {
			return nil, errors.New("管理员密码不能超过 72 个 UTF-8 字节")
		}
		// Match the browser's lowercase hex digest. Only the salted verifier leaves the launcher.
		digest := sha256.Sum256([]byte(password))
		hash, err := bcrypt.GenerateFromPassword(hex.AppendEncode(nil, digest[:]), 12)
		if err != nil {
			return nil, errors.New("管理员密码哈希生成失败")
		}
		auth["username"], auth["passwordSha256Bcrypt"], auth["sessionTTL"] = cp.Auth.Username, string(hash), cp.Auth.SessionTTL
	}
	return line(object{
		"database": db, "server": object{"listen": cp.Listen}, "auth": auth, "skills": cp.Skills, "environment": environment,
		"docker": object{"image": w.Image, "network": w.Network, "cpu": w.CPU, "memoryMB": w.MemoryMB,
			"maxConcurrency": schedule.MaxConcurrency, "pollInterval": schedule.PollInterval, "runsDir": cp.RunsDir},
		"scheduler":  object{"cronEnabled": schedule.CronEnabled, "timezone": schedule.Timezone},
		"recordSink": records, "browser": object{"endpointEnv": cdp}, "models": models, "credentials": credentials,
	})
}

func (c config) sinkInput(db resolvedDB) ([]byte, error) {
	s := c.DataSink
	kafka := object{"brokers": c.Kafka.Brokers, "topic": c.Kafka.Topic, "groupId": s.GroupID, "deadLetterTopic": s.DeadLetterTopic}
	if s.MaxFetchBytes != nil {
		kafka["maxFetchBytes"] = *s.MaxFetchBytes
	}
	settings := struct {
		Startup    *string `json:"startupTimeout,omitempty"`
		Shutdown   *string `json:"shutdownTimeout,omitempty"`
		Partitions *int    `json:"maxConcurrentPartitions,omitempty"`
		Batches    *int    `json:"maxInFlightBatches,omitempty"`
		Initial    *string `json:"retryInitial,omitempty"`
		Max        *string `json:"retryMax,omitempty"`
	}{s.StartupTimeout, s.ShutdownTimeout, s.MaxConcurrentPartitions, s.MaxInFlightBatches, s.RetryInitial, s.RetryMax}
	return line(object{"database": db, "kafka": kafka, "service": settings})
}
