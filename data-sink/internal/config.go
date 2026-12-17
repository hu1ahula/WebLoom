package sink

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Database Database `yaml:"database"`
	Kafka    Kafka    `yaml:"kafka"`
	Service  Settings `yaml:"service"`
}

type Database struct {
	Host           string `yaml:"host"`
	Port           uint16 `yaml:"port"`
	Name           string `yaml:"name"`
	User           string `yaml:"user"`
	Password       string `yaml:"password"`
	SSLMode        string `yaml:"sslmode"`
	MaxConnections int32  `yaml:"maxConnections"`
}

type Kafka struct {
	Brokers         []string `yaml:"brokers"`
	Topic           string   `yaml:"topic"`
	GroupID         string   `yaml:"groupId"`
	DeadLetterTopic string   `yaml:"deadLetterTopic"`
	MaxFetchBytes   int32    `yaml:"maxFetchBytes"`
}

type Settings struct {
	StartupTimeout          time.Duration `yaml:"startupTimeout"`
	ShutdownTimeout         time.Duration `yaml:"shutdownTimeout"`
	MaxConcurrentPartitions int           `yaml:"maxConcurrentPartitions"`
	MaxInFlightBatches      int           `yaml:"maxInFlightBatches"`
	RetryInitial            time.Duration `yaml:"retryInitial"`
	RetryMax                time.Duration `yaml:"retryMax"`
}

// LoadConfig strictly decodes one YAML document. It never dials a dependency.
func LoadConfig(path string) (Config, error) {
	if path == "-" {
		// One line from the launcher. EOF on the remaining pipe requests shutdown.
		line, err := bufio.NewReader(os.Stdin).ReadBytes('\n')
		if err != nil {
			return Config{}, errors.New("未收到完整的 Data Sink 配置")
		}
		return decodeConfig(bytes.NewReader(line), true)
	}
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("无法打开配置文件 %s", path)
	}
	defer f.Close()
	return decodeConfig(f, false)
}

func decodeConfig(r io.Reader, managed bool) (Config, error) {
	c := Config{
		Database: Database{Port: 5432, SSLMode: "disable", MaxConnections: 8},
		Kafka:    Kafka{MaxFetchBytes: 4 << 20},
		Service: Settings{
			StartupTimeout: 15 * time.Second, ShutdownTimeout: 20 * time.Second,
			MaxConcurrentPartitions: 4, MaxInFlightBatches: 8,
			RetryInitial: 500 * time.Millisecond, RetryMax: 30 * time.Second,
		},
	}
	d := yaml.NewDecoder(r)
	d.KnownFields(true)
	if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF {
		// Decoder errors may contain a literal credential from the YAML file.
		return Config{}, errors.New("配置格式或字段错误，请检查 Data Sink 配置，只允许一个 YAML 文档")
	}
	if !managed {
		if password, ok := os.LookupEnv("SINK_DB_PASSWORD"); ok {
			c.Database.Password = password
		}
	}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

var hostPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
var topicPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,249}$`)

func validHost(host string) bool {
	return net.ParseIP(host) != nil || hostPattern.MatchString(host)
}

func validTopic(topic string) bool {
	return topic != "." && topic != ".." && topicPattern.MatchString(topic)
}

func (c Config) Validate() error {
	d := c.Database
	if !validHost(d.Host) || d.Port == 0 || strings.TrimSpace(d.Name) == "" || strings.TrimSpace(d.User) == "" {
		return errors.New("请检查 database.host、port、name 和 user")
	}
	if d.MaxConnections < 1 || !slices.Contains([]string{"disable", "require", "verify-ca", "verify-full"}, d.SSLMode) {
		return errors.New("请检查 database.maxConnections 和 sslmode")
	}
	k := c.Kafka
	if len(k.Brokers) == 0 {
		return errors.New("缺少 kafka.brokers")
	}
	for i, addr := range k.Brokers {
		host, port, err := net.SplitHostPort(addr)
		n, parseErr := strconv.ParseUint(port, 10, 16)
		if err != nil || !validHost(host) || parseErr != nil || n == 0 {
			return fmt.Errorf("kafka.brokers[%d] 应为 host:port", i)
		}
	}
	if !validTopic(k.Topic) || strings.TrimSpace(k.GroupID) == "" || strings.TrimSpace(k.GroupID) != k.GroupID {
		return errors.New("请检查 kafka.topic 和 groupId")
	}
	if k.DeadLetterTopic != "" && (!validTopic(k.DeadLetterTopic) || k.Topic == k.DeadLetterTopic) {
		return errors.New("kafka.deadLetterTopic 必须是有效且不同于源 Topic 的名称")
	}
	if k.MaxFetchBytes < 1<<20 {
		return errors.New("kafka.maxFetchBytes 不能小于 1 MiB")
	}
	s := c.Service
	if s.StartupTimeout <= 0 || s.ShutdownTimeout <= 0 {
		return errors.New("service.startupTimeout 和 shutdownTimeout 必须大于零")
	}
	if s.MaxConcurrentPartitions < 1 || s.MaxInFlightBatches < s.MaxConcurrentPartitions {
		return errors.New("service.maxInFlightBatches 必须大于或等于 maxConcurrentPartitions，且二者均为正数")
	}
	if s.RetryInitial <= 0 || s.RetryMax < s.RetryInitial {
		return errors.New("service.retryInitial 必须大于零且不超过 retryMax")
	}
	return nil
}
