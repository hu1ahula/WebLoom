package launcher

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

// A reference holds the variable name, never its value.
type reference string

var refPattern = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*)\}$`)

func (r *reference) UnmarshalYAML(n *yaml.Node) error {
	m := refPattern.FindStringSubmatch(n.Value)
	if n.Kind != yaml.ScalarNode || m == nil {
		return errors.New("无效的凭证引用")
	}
	*r = reference(m[1])
	return nil
}

type secrets struct {
	file        map[string]string
	template    bool
	diagnostics []string
}

func loadSecrets(path string, template bool) (*secrets, error) {
	s := &secrets{template: template}
	if template {
		return s, nil
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, errors.New("无法读取所选 YAML 同目录的 .env，请检查文件权限")
	}
	// Credentials are literals. Protect dollar signs from godotenv interpolation,
	// including references to earlier entries, without touching process state.
	bad := errors.New(".env 格式错误，请检查变量名、引号和重复定义；不支持嵌套引用")
	if bytes.IndexByte(b, 0) >= 0 {
		return nil, bad
	}
	s.file = map[string]string{}
	for _, line := range strings.Split(strings.TrimPrefix(string(b), "\uFEFF"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		entry, err := godotenv.Unmarshal(strings.ReplaceAll(line, "$", "\x00"))
		if err != nil || len(entry) != 1 || !strings.Contains(line, "=") {
			return nil, bad
		}
		for name, value := range entry {
			if _, dup := s.file[name]; dup || !refPattern.MatchString("${"+name+"}") {
				return nil, bad
			}
			value = strings.ReplaceAll(value, "\x00", "$")
			if strings.Contains(value, "${") || strings.Contains(value, "$(") || strings.ContainsAny(value, "\r\n") {
				return nil, bad
			}
			s.file[name] = value
		}
	}
	return s, nil
}

func (s *secrets) resolve(field string, ref reference, required bool) (string, error) {
	if ref == "" && required {
		return "", fmt.Errorf("%s 缺少 ${NAME} 引用", field)
	}
	if s.template {
		return "", nil
	}
	var value string
	source := "未设置"
	if ref != "" {
		if v, ok := os.LookupEnv(string(ref)); ok {
			value, source = v, "进程环境变量"
		} else if v, ok := s.file[string(ref)]; ok {
			value, source = v, ".env"
		}
	}
	status := "已配置"
	if strings.TrimSpace(value) == "" {
		value, status = "", "空值"
		if required {
			return "", fmt.Errorf("%s 缺少有效凭证（来源：%s）", field, source)
		}
	} else if strings.ContainsAny(value, "\r\n") || strings.Contains(value, "${") || strings.Contains(value, "$(") {
		return "", fmt.Errorf("%s 不支持多行或嵌套引用", field)
	} else if field == "browser.cdpEndpoint" {
		status = cdpTarget(value)
	}
	s.diagnostics = append(s.diagnostics, fmt.Sprintf("%s：%s（来源：%s）", field, status, source))
	return value, nil
}

func cdpTarget(value string) string {
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || (u.Scheme != "ws" && u.Scheme != "wss" && u.Scheme != "https" && u.Scheme != "http") {
		return "地址格式异常"
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	target := "其他主机"
	if host == "localhost" || net.ParseIP(host).IsLoopback() {
		target = "回环地址（桥接时指向容器自身）"
	} else if host == "host.docker.internal" {
		target = host
	}
	if u.Port() != "" {
		target += ":" + u.Port()
	}
	return u.Scheme + "://" + target
}
