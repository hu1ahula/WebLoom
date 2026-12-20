// Package skill owns the on-disk Skill library. A single Library is shared by
// HTTP handlers, task writes and the scheduler; it never executes user files.
package skill

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

const (
	entry      = "SKILL.md"
	maxFiles   = 200
	maxDepth   = 10
	maxEntries = maxFiles * (maxDepth + 1) // Bound empty directories as well.
	MB         = 1 << 20
)

type Limits struct {
	Edit     int64 `yaml:"maxEditSizeMB" json:"maxEditSizeMB"`
	File     int64 `yaml:"maxFileSizeMB" json:"maxFileSizeMB"`
	Total    int64 `yaml:"maxTotalSizeMB" json:"maxTotalSizeMB"`
	Assembly int64 `yaml:"maxAssemblySizeMB" json:"maxAssemblySizeMB"`
}

func DefaultLimits() Limits { return Limits{1, 10, 20, 50} }
func (l Limits) Validate() error {
	if l.Edit < 1 || l.Edit > l.File || l.File > l.Total || l.Total > l.Assembly || l.Assembly > 1024 {
		return errors.New("skills 容量配置须满足 1 ≤ maxEditSizeMB ≤ maxFileSizeMB ≤ maxTotalSizeMB ≤ maxAssemblySizeMB ≤ 1024")
	}
	return nil
}

// Only these errors can be shown to a client. Never return physical paths.
type Error struct {
	Status        int
	Code, Message string
}

func (e *Error) Error() string  { return e.Message }
func invalid(msg string) error  { return &Error{400, "invalid_skill", msg} }
func conflict(msg string) error { return &Error{409, "skill_conflict", msg} }
func large(msg string) error    { return &Error{413, "skill_limit", msg} }

var (
	unsafePath = &Error{403, "skill_path", "禁止访问该路径、链接或特殊文件"}
	missing    = &Error{404, "skill_missing", "Skill 或文件不存在"}
	changed    = conflict("文件或目录已发生变化，请刷新后重试")
	binaryFile = &Error{415, "skill_binary", "仅支持编辑 UTF-8 文本文件"}
)

func Public(err error) *Error {
	var e *Error
	switch {
	case errors.As(err, &e):
		return e
	case errors.Is(err, fs.ErrNotExist):
		return missing
	case errors.Is(err, fs.ErrExist):
		return &Error{409, "skill_conflict", "目标已存在，请使用其他名称"}
	case errors.Is(err, fs.ErrPermission):
		return unsafePath
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return &Error{504, "skill_timeout", "Skill 操作已中止"}
	default:
		return &Error{500, "skill_io", "Skill 操作失败，请检查文件及权限"}
	}
}

type Library struct {
	root   *os.Root
	limits Limits
	mu     sync.RWMutex
}

func (l *Library) Limits() Limits { return l.limits }
func (l *Library) Close() error   { return l.root.Close() }

// Launcher pins the managed service's working directory to control-plane/backend.
// Standalone servers use their backend config's directory, not the caller's cwd.
func OpenBackend(filename, runs string, limits Limits) (*Library, error) {
	backend, err := filepath.Abs(filepath.Dir(filename))
	if err != nil || filepath.Base(backend) != "backend" || filepath.Base(filepath.Dir(backend)) != "control-plane" {
		return nil, errors.New("无法定位 control-plane/backend，请检查后端部署目录和独立配置位置")
	}
	base, err := filepath.EvalSymlinks(filepath.Dir(backend))
	if err != nil {
		return nil, errors.New("无法定位 control-plane 目录")
	}
	dir := filepath.Join(base, "skills")
	archive, err := filepath.EvalSymlinks(runs)
	if err == nil {
		archive, err = filepath.Abs(archive)
	}
	if err != nil || within(dir, archive) || within(archive, dir) {
		return nil, errors.New("Skill 目录和执行归档必须独立")
	}
	return Open(dir, limits)
}
func within(dir, file string) bool {
	p, err := filepath.Rel(dir, file)
	return err == nil && filepath.IsLocal(p)
}

func Open(dir string, limits Limits) (*Library, error) {
	if err := limits.Validate(); err != nil {
		return nil, err
	}
	if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, errors.New("无法创建 Skill 目录")
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || special(st) {
		return nil, unsafePath
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.New("无法打开 Skill 目录")
	}
	return &Library{root: r, limits: limits}, nil
}

var identifier = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|conin\$|conout\$|com[0-9¹²³]|lpt[0-9¹²³])$`)

// A DOS short-name alias must not make hidden or excluded files addressable.
var shortAlias = regexp.MustCompile(`(?i)^[^.]{1,6}~[0-9]+(\.[^.]{1,3})?$`)

func ValidName(name string) bool {
	return len(name) <= 64 && identifier.MatchString(name) && !reserved.MatchString(name)
}
func ignored(s string) bool {
	lower := strings.ToLower(s)
	return strings.HasPrefix(s, ".") || strings.HasSuffix(s, "~") || strings.HasSuffix(lower, ".swp") || strings.HasSuffix(lower, ".tmp") || strings.HasSuffix(lower, ".bak")
}
func ValidPath(p string) bool {
	if !fs.ValidPath(p) || p == "." || len(p) > 2048 || strings.Count(p, "/") > maxDepth || strings.ContainsAny(p, `\:<>"|?*`) || strings.IndexFunc(p, unicode.IsControl) >= 0 {
		return false
	}
	for part := range strings.SplitSeq(p, "/") {
		base, _, _ := strings.Cut(part, ".")
		if ignored(part) || len(part) > 255 || strings.TrimRight(part, " .") != part || reserved.MatchString(strings.TrimRight(base, " ")) || shortAlias.MatchString(part) {
			return false
		}
	}
	return true
}

// Keep this check aligned with the Worker reader. Some PDFs and invalid
// binary attachments contain only bytes that are individually valid UTF-8.
func text(b []byte) bool {
	if !utf8.Valid(b) || (len(b) >= 5 && string(b[:5]) == "%PDF-") {
		return false
	}
	for _, ch := range b {
		if ch < 32 && ch != '\n' && ch != '\r' && ch != '\t' && ch != '\f' {
			return false
		}
	}
	return true
}

// os.Root confines traversal even when a local editor changes the tree. Also
// reject in-root redirects, including Windows reparse points and file aliases.
func check(r *os.Root, p string) (fs.FileInfo, error) {
	if !ValidPath(p) {
		return nil, unsafePath
	}
	var st fs.FileInfo
	var err error
	cur := ""
	for part := range strings.SplitSeq(p, "/") {
		if cur != "" {
			cur += "/"
		}
		cur += part
		st, err = r.Lstat(cur)
		if err != nil {
			return nil, err
		}
		if special(st) || (!st.IsDir() && !st.Mode().IsRegular()) || (cur != p && !st.IsDir()) {
			return nil, unsafePath
		}
	}
	return st, nil
}
func (l *Library) open(name string) (*os.Root, error) {
	if !ValidName(name) {
		return nil, invalid("Skill 名称须为 1–64 位小写字母、数字和单个连字符")
	}
	st, err := check(l.root, name)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, unsafePath
	}
	return l.root.OpenRoot(name)
}

// A read lease spans validation and the database commit. Deletion takes the
// same library's exclusive lock before checking references. Empty tasks need no library.
func (l *Library) Acquire(ctx context.Context, names []string) (func(), error) {
	if len(names) == 0 {
		return func() {}, nil
	}
	if l == nil {
		return nil, invalid("Skill 目录不可用")
	}
	l.mu.RLock()
	if err := l.selected(ctx, names, nil); err != nil {
		l.mu.RUnlock()
		return nil, err
	}
	return l.mu.RUnlock, nil
}

func (l *Library) Delete(ctx context.Context, name string, inUse func(context.Context, string) (bool, error)) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	r, err := l.open(name)
	if err != nil {
		return err
	}
	r.Close()
	used, err := inUse(ctx, name)
	if err != nil {
		return errors.New("引用检查失败")
	}
	if used {
		return conflict("该 Skill 仍被任务或待装配的执行引用，请先解除引用或等待装配完成。")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return l.root.RemoveAll(name)
}
