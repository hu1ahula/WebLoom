package platform

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/joho/godotenv"
)

type WorkerVariable struct {
	Name        string `yaml:"name" json:"name"`
	Description string `yaml:"description" json:"description"`
	Value       string `yaml:"value" json:"-"`
}

var variableRef = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*)\}$`)

// Standalone YAML has no launcher. Preserve literal dollars instead of letting
// godotenv expand references to other credentials in the file.
func (c *Config) resolveEnvironment(data []byte) error {
	var file map[string]string
	for i, v := range c.Environment {
		m := variableRef.FindStringSubmatch(v.Value)
		if m == nil {
			continue
		}
		if strings.EqualFold(m[1], "ADMIN_PASSWORD") || strings.EqualFold(m[1], "CONTROL_DB_PASSWORD") {
			return errors.New("Worker 环境变量不能引用管理员或数据库密码")
		}
		if file == nil {
			var err error
			raw := strings.TrimPrefix(string(data), "\uFEFF")
			file, err = godotenv.Unmarshal(strings.ReplaceAll(raw, "$", "\x00"))
			if err != nil || strings.ContainsRune(raw, 0) {
				return errors.New("配置文件同目录的 .env 格式错误")
			}
		}
		value, ok := os.LookupEnv(m[1])
		if !ok {
			value = strings.ReplaceAll(file[m[1]], "\x00", "$")
		}
		c.Environment[i].Value = value
	}
	return nil
}

func (c Config) validateEnvironment() error {
	seen := make(map[string]bool)
	for _, v := range c.Environment {
		if v.Name == "" || seen[v.Name] || strings.ContainsAny(v.Name, "=\x00") {
			return errors.New("环境变量需要唯一且可用于 NAME=value 的名称")
		}
		seen[v.Name] = true
		if strings.TrimSpace(v.Value) == "" || strings.ContainsAny(v.Value, "\r\n\x00") || strings.Contains(v.Value, "${") || strings.Contains(v.Value, "$(") {
			return fmt.Errorf("环境变量 %s 需要非空单行值，不支持拼接或嵌套引用", v.Name)
		}
	}
	return nil
}

// Never interpret task-supplied names as lookups in the host environment.
func (c Config) SelectedEnvironment(names []string) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	available := make(map[string]string, len(c.Environment))
	for _, v := range c.Environment {
		available[v.Name] = v.Value
	}
	env := make([]string, 0, len(names))
	for _, name := range names {
		value, ok := available[name]
		if !ok || value == "" {
			return nil, errors.New("所选环境变量不存在或重复，请检查任务执行配置")
		}
		delete(available, name)
		env = append(env, name+"="+value)
	}
	return env, nil
}
