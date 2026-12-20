package platform

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"crawler/control-plane/internal/skill"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
	"gopkg.in/yaml.v3"
)

type Database struct {
	Host           string `yaml:"host"`
	Port           uint16 `yaml:"port"`
	Name           string `yaml:"name"`
	User           string `yaml:"user"`
	Password       string `yaml:"password"`
	SSLMode        string `yaml:"sslmode"`
	MaxConnections int32  `yaml:"maxConnections"`
}

type Docker struct {
	Image          string        `yaml:"image"`
	Network        string        `yaml:"network"`
	CPU            float64       `yaml:"cpu"`
	MemoryMB       int64         `yaml:"memoryMB"`
	MaxConcurrency int           `yaml:"maxConcurrency"`
	PollInterval   time.Duration `yaml:"pollInterval"`
	RunsDir        string        `yaml:"runsDir"`
}

type Model struct {
	ID      string `yaml:"id"`
	BaseURL string `yaml:"baseURL"`
	KeyEnv  string `yaml:"keyEnv"`
}

type Scheduling struct {
	CronEnabled bool   `yaml:"cronEnabled"`
	Timezone    string `yaml:"timezone"`
}

func (s Scheduling) Location() (*time.Location, error) {
	if s.Timezone == "" {
		return time.UTC, nil
	}
	return time.LoadLocation(s.Timezone)
}

type RecordSink struct {
	Type  string `yaml:"type"`
	Kafka struct {
		Brokers      []string `yaml:"brokers"`
		Topic        string   `yaml:"topic"`
		LoopbackHost string   `yaml:"loopbackHost"`
	} `yaml:"kafka"`
}

var kafkaHost = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,252}$`)
var kafkaTopic = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,249}$`)

func (s RecordSink) validate() error {
	switch s.Type {
	case "", "local":
		return nil
	case "kafka":
	default:
		return errors.New("recordSink.type 只支持 local 或 kafka")
	}
	k := s.Kafka
	if !kafkaTopic.MatchString(k.Topic) || k.Topic == "." || k.Topic == ".." || len(k.Brokers) == 0 {
		return errors.New("请配置 recordSink.kafka.brokers 和有效的 topic")
	}
	for i, addr := range k.Brokers {
		host, port, err := net.SplitHostPort(addr)
		n, parseErr := strconv.ParseUint(port, 10, 16)
		if err != nil || parseErr != nil || n == 0 || len(port) > 5 || !kafkaHost.MatchString(host) || strings.HasPrefix(addr, "[") {
			return fmt.Errorf("recordSink.kafka.brokers[%d] 应为主机名或 IPv4 加端口", i)
		}
	}
	if k.LoopbackHost != "" && !kafkaHost.MatchString(k.LoopbackHost) {
		return errors.New("recordSink.kafka.loopbackHost 只接受主机名或 IPv4，不带端口")
	}
	return nil
}

type Auth struct {
	Enabled      *bool         `yaml:"enabled"`
	Username     string        `yaml:"username"`
	PasswordHash string        `yaml:"passwordSha256Bcrypt" json:"-"`
	SessionTTL   time.Duration `yaml:"sessionTTL"`
}

func (a Auth) IsEnabled() bool { return a.Enabled == nil || *a.Enabled }

func defaultAuth() Auth { return Auth{Username: "admin", SessionTTL: 7 * 24 * time.Hour} }

func (a Auth) validate() error {
	if !a.IsEnabled() {
		return nil
	}
	if a.Username == "" || strings.TrimSpace(a.Username) != a.Username || len(a.Username) > 128 || strings.ContainsAny(a.Username, "\r\n") {
		return errors.New("auth.username 不能为空、含首尾空白或超过 128 字节")
	}
	if a.SessionTTL < time.Second || a.SessionTTL > 365*24*time.Hour || a.SessionTTL%time.Second != 0 {
		return errors.New("auth.sessionTTL 必须是 1 秒至 365 天之间的整秒时长")
	}
	if cost, err := bcrypt.Cost([]byte(a.PasswordHash)); err != nil || cost != 12 || !regexp.MustCompile(`^\$2a\$12\$[./A-Za-z0-9]{53}$`).MatchString(a.PasswordHash) {
		return errors.New("管理员密码缺失或哈希无效，请配置 ADMIN_PASSWORD（最多 72 个 UTF-8 字节）")
	}
	return nil
}

type Config struct {
	Skills     skill.Limits   `yaml:"skills"`
	Library    *skill.Library `yaml:"-" json:"-"`
	Auth       Auth           `yaml:"auth"`
	RecordSink RecordSink     `yaml:"recordSink"`
	Scheduler  Scheduling     `yaml:"scheduler"`
	Database   Database       `yaml:"database"`
	Server     struct {
		Listen         string `yaml:"listen"`
		LegacyTokenEnv string `yaml:"tokenEnv,omitempty"` // Accepted only for existing local YAML files; ignored.
	} `yaml:"server"`
	Docker  Docker `yaml:"docker"`
	Browser struct {
		EndpointEnv string `yaml:"endpointEnv"`
	} `yaml:"browser"`
	Environment []WorkerVariable `yaml:"environment"`
	Models      []Model          `yaml:"models"`
	fileEnv     map[string]string
	unified     bool
}

// Keep .env local to this configuration. Never change the process environment
// (Docker, PostgreSQL and other clients also read environment variables).
func (c Config) lookupEnv(name string) (string, bool) {
	// Managed input has already been resolved and scoped by the launcher.
	if c.unified {
		value, ok := c.fileEnv[name]
		return value, ok
	}
	if value, ok := os.LookupEnv(name); ok {
		return value, true
	}
	value, ok := c.fileEnv[name]
	return value, ok
}

// Credential resolves the same value for Worker injection and event redaction.
func (c Config) Credential(name string) string {
	value, _ := c.lookupEnv(name)
	return value
}

// CDPDiagnostic reports only the source and a safe classification, never the
// configured URL, arbitrary host names, query parameters or parser errors.
func (c Config) CDPDiagnostic() (source, target string) {
	name := c.Browser.EndpointEnv
	if name == "" {
		return "未配置 browser.endpointEnv", "未设置"
	}
	endpoint, found := c.lookupEnv(name)
	if !found {
		if c.unified {
			return "统一配置未找到对应变量", "未设置"
		}
		if c.fileEnv == nil {
			return "进程未设置且配置目录无 .env", "未设置"
		}
		return ".env 已加载但未找到对应变量", "未设置"
	}
	source = ".env"
	if c.unified {
		source = "统一配置"
	} else if _, ok := os.LookupEnv(name); ok {
		if _, exists := c.fileEnv[name]; exists {
			source = "进程环境变量（覆盖 " + source + "）"
		} else {
			source = "进程环境变量"
		}
	}
	if endpoint == "" {
		return source, "空值"
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || !slices.Contains([]string{"ws", "wss", "http", "https"}, u.Scheme) {
		return source, "地址格式异常"
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	switch {
	case host == "localhost" || net.ParseIP(host).IsLoopback():
		target = "回环地址（桥接模式下指向 Worker 容器自身）"
	case host == "host.docker.internal":
		target = "host.docker.internal"
	default:
		target = "其他主机"
	}
	if u.Port() != "" {
		target += ":" + u.Port()
	}
	return source, u.Scheme + "://" + target
}

func LoadConfig(filename string) (Config, error) {
	if filename == "-" {
		return ReadManagedConfig(os.Stdin)
	}
	c := Config{Auth: defaultAuth(), Skills: skill.DefaultLimits()}
	f, err := os.Open(filename)
	if err != nil {
		return c, err
	}
	defer f.Close()
	d := yaml.NewDecoder(f)
	d.KnownFields(true)
	if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF {
		return c, errors.New("配置文件格式或字段错误，请检查独立后端配置格式")
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(filename), ".env"))
	if err == nil {
		values, parseErr := godotenv.Unmarshal(strings.TrimPrefix(string(data), "\uFEFF"))
		if parseErr != nil {
			// Parser errors may contain the original line, including credentials.
			return Config{}, errors.New("配置文件同目录的 .env 格式错误，请检查变量名和引号")
		}
		c.fileEnv = values
	} else if !errors.Is(err, os.ErrNotExist) {
		return Config{}, errors.New("无法读取配置文件同目录的 .env，请检查文件和权限")
	}
	if err := c.resolveEnvironment(data); err != nil {
		return Config{}, err
	}
	// Standalone mode has no launcher. Never retain the administrator password as a Worker credential.
	c.Auth.PasswordHash = ""
	if c.Auth.IsEnabled() {
		password := c.Credential("ADMIN_PASSWORD")
		if strings.TrimSpace(password) != "" && len(password) <= 72 {
			digest := sha256.Sum256([]byte(password))
			hash, err := bcrypt.GenerateFromPassword(hex.AppendEncode(nil, digest[:]), 12)
			if err != nil {
				return Config{}, errors.New("管理员密码哈希生成失败")
			}
			c.Auth.PasswordHash = string(hash)
		}
	}
	delete(c.fileEnv, "ADMIN_PASSWORD")
	return c.finishConfig()
}

// The launcher sends a single JSON line, then keeps the pipe open until shutdown.
func ReadManagedConfig(r io.Reader) (Config, error) {
	line, err := bufio.NewReader(r).ReadBytes('\n')
	var doc struct {
		Config      `yaml:",inline"`
		Credentials map[string]string `yaml:"credentials"`
	}
	doc.Config.Auth = defaultAuth()
	doc.Config.Skills = skill.DefaultLimits()
	d := yaml.NewDecoder(bytes.NewReader(line))
	d.KnownFields(true)
	if err != nil || d.Decode(&doc) != nil || d.Decode(new(any)) != io.EOF {
		return Config{}, errors.New("统一配置中的 Control Plane 字段或格式错误")
	}
	doc.Config.fileEnv = doc.Credentials
	doc.Config.unified = true
	return doc.Config.finishConfig()
}

func (c Config) finishConfig() (Config, error) {
	if p, ok := c.lookupEnv("CONTROL_DB_PASSWORD"); !c.unified && ok {
		c.Database.Password = p
	}
	db := c.Database
	if db.Host == "" || strings.ContainsAny(db.Host, "/?#@, ") || db.Port == 0 ||
		db.Name == "" || db.User == "" || db.MaxConnections < 1 ||
		!slices.Contains([]string{"disable", "require", "verify-ca", "verify-full"}, db.SSLMode) {
		return c, errors.New("请检查 database 的地址、端口、库名、用户、sslmode 和连接数")
	}
	return c, nil
}

// Migration only needs database settings; validate runtime dependencies separately.
func (c Config) ValidateServer() error {
	host, _, err := net.SplitHostPort(c.Server.Listen)
	if err != nil {
		return errors.New("server.listen 应为 host:port")
	}
	if host != "localhost" && !net.ParseIP(host).IsLoopback() {
		return errors.New("开发模式仅允许本机监听，请将 server.listen 设为 127.0.0.1:8080 等回环地址")
	}
	if err := c.validateEnvironment(); err != nil {
		return err
	}
	if err := c.Skills.Validate(); err != nil {
		return err
	}
	if err := c.Auth.validate(); err != nil {
		return err
	}
	if strings.EqualFold(c.Browser.EndpointEnv, "ADMIN_PASSWORD") {
		return errors.New("浏览器凭证不能使用管理员密码变量")
	}
	if err := c.RecordSink.validate(); err != nil {
		return err
	}
	if _, err := c.Scheduler.Location(); err != nil {
		return errors.New("scheduler.timezone 无效")
	}
	d := c.Docker
	if d.Image == "" || d.Network == "" || d.RunsDir == "" || !(d.CPU >= 0.01 && d.CPU <= 1024) ||
		d.MemoryMB < 64 || d.MemoryMB > 1<<30 || d.MaxConcurrency < 1 || d.MaxConcurrency > 1024 ||
		d.PollInterval < 50*time.Millisecond {
		return errors.New("docker 配置无效，请检查镜像、网络、资源上限、轮询间隔和产物目录")
	}
	if len(c.Models) == 0 {
		return errors.New("至少配置一个模型")
	}
	seen := map[string]bool{}
	for i, m := range c.Models {
		u, err := url.Parse(m.BaseURL)
		if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
			(u.Scheme != "http" && u.Scheme != "https") || strings.TrimSpace(m.ID) == "" || seen[m.ID] || m.KeyEnv == "" || strings.EqualFold(m.KeyEnv, "ADMIN_PASSWORD") {
			return fmt.Errorf("models[%d] 的模型 ID、地址或凭证引用无效", i)
		}
		seen[m.ID] = true
	}
	return nil
}

func (c Config) Model(id string) (Model, bool) {
	for _, m := range c.Models {
		if m.ID == id {
			return m, true
		}
	}
	return Model{}, false
}

// Inject runtime settings into Docker, never into the task snapshot.
func (c Config) WorkerEnv(id string, browser bool) ([]string, error) {
	m, ok := c.Model(id)
	if !ok {
		return nil, errors.New("模型配置不存在")
	}
	key := c.Credential(m.KeyEnv)
	if key == "" {
		return nil, errors.New("未设置模型凭证环境变量")
	}
	if err := c.RecordSink.validate(); err != nil {
		return nil, err
	}
	env := []string{"CRAWL_MODEL_ID=" + id, "CRAWL_MODEL_BASE_URL=" + m.BaseURL, "CRAWL_MODEL_API_KEY=" + key}
	if c.RecordSink.Type == "kafka" {
		k := c.RecordSink.Kafka
		env = append(env, "CRAWL_RECORD_SINK=kafka", "CRAWL_KAFKA_BROKERS="+strings.Join(k.Brokers, ","), "CRAWL_KAFKA_TOPIC="+k.Topic)
		if k.LoopbackHost != "" {
			env = append(env, "CRAWL_KAFKA_LOOPBACK_HOST="+k.LoopbackHost)
		}
	} else {
		env = append(env, "CRAWL_RECORD_SINK=local")
	}
	if browser {
		endpoint := c.Credential(c.Browser.EndpointEnv)
		if endpoint == "" {
			return nil, errors.New("未设置浏览器 CDP 环境变量")
		}
		env = append(env, "CRAWL_CDP_ENDPOINT="+endpoint)
	}
	return env, nil
}
