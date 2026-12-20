package skill

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

type Info struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Valid       bool       `json:"valid"`
	Issues      []string   `json:"issues"`
	UpdatedAt   *time.Time `json:"updatedAt"`
}
type Node struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Type     string `json:"type"`
	Size     int64  `json:"size"`
	Children []Node `json:"children,omitempty"`
}

type manifest struct {
	paths []string
	files map[string]fs.FileInfo
	total int64
	count int
}

// List metadata, never load reference bodies on the selection path. The same
// walk supplies the tree and the allow-list for export and Docker delivery.
func (l *Library) scan(ctx context.Context, r *os.Root) (*manifest, error) {
	m := &manifest{files: map[string]fs.FileInfo{}}
	seen := map[string]bool{}
	err := fs.WalkDir(r.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if ignored(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if len(m.paths) >= maxEntries {
			return large("目录条目过多")
		}
		if !ValidPath(p) || seen[strings.ToLower(p)] {
			return unsafePath
		}
		seen[strings.ToLower(p)] = true
		st, err := r.Lstat(p)
		if err != nil {
			return err
		}
		if special(st) || !(st.Mode().IsRegular() || st.IsDir()) || st.IsDir() != d.IsDir() {
			return unsafePath
		}
		if st.IsDir() {
			if strings.Count(p, "/") >= maxDepth {
				return large("目录深度不能超过 10 层")
			}
		} else {
			m.count++
			m.total += st.Size()
			if m.count > maxFiles {
				return large("单个 Skill 最多 200 个文件")
			}
			if st.Size() > l.limits.File*MB || m.total > l.limits.Total*MB {
				return large("文件或 Skill 总容量超限")
			}
			// Metadata is enough to check links on Unix. Windows requires a handle.
			if err := checkLinks(r, p, st); err != nil {
				return err
			}
		}
		m.paths = append(m.paths, p)
		m.files[p] = st
		return nil
	})
	return m, err
}
func (m *manifest) tree() []Node {
	children := map[string][]Node{}
	for i := len(m.paths) - 1; i >= 0; i-- {
		p := m.paths[i]
		st := m.files[p]
		n := Node{Name: path.Base(p), Path: p, Type: "file", Size: st.Size()}
		if st.IsDir() {
			n.Type = "directory"
			n.Size = 0
			n.Children = children[p]
			slices.Reverse(n.Children)
		}
		dir := path.Dir(p)
		children[dir] = append(children[dir], n)
	}
	roots := children["."]
	slices.Reverse(roots)
	if roots == nil {
		return []Node{}
	}
	return roots
}
func (m *manifest) unchanged(other *manifest) bool {
	if !slices.Equal(m.paths, other.paths) {
		return false
	}
	for p, a := range m.files {
		b := other.files[p]
		if !os.SameFile(a, b) || a.Size() != b.Size() || !a.ModTime().Equal(b.ModTime()) {
			return false
		}
	}
	return true
}

// Validate only discovery fields. Keep the user's original YAML and body intact.
func parse(raw []byte) (string, string, error) {
	if !text(raw) {
		return "", "", binaryFile
	}
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	bad := invalid("SKILL.md 需要有效的 YAML Frontmatter、name 和 description")
	if !bytes.HasPrefix(raw, []byte("---\n")) {
		return "", "", bad
	}
	header, rest, ok := bytes.Cut(raw[3:], []byte("\n---"))
	if !ok || (len(rest) > 0 && rest[0] != '\n') {
		return "", "", bad
	}
	var data map[string]any
	if yaml.Unmarshal(header, &data) != nil {
		return "", "", bad
	}
	name, _ := data["name"].(string)
	desc, _ := data["description"].(string)
	if !ValidName(name) || strings.TrimSpace(desc) == "" || utf8.RuneCountInString(desc) > 1024 {
		return "", "", bad
	}
	if v, ok := data["disable-model-invocation"]; ok && v != false {
		return "", "", invalid("Skill 必须允许模型发现")
	}
	return name, desc, nil
}
func describe(name string, raw []byte) (string, error) {
	n, desc, err := parse(raw)
	if err == nil && n != name {
		return "", invalid("SKILL.md 的 name 必须与目录名一致")
	}
	return desc, err
}
func (l *Library) inspect(ctx context.Context, name string, r *os.Root) (Info, *manifest, error) {
	item := Info{Name: name, Issues: []string{}}
	m, err := l.scan(ctx, r)
	if err != nil {
		return item, nil, err
	}
	st := m.files[entry]
	if st == nil || st.IsDir() {
		return item, nil, invalid("缺少 SKILL.md")
	}
	at := st.ModTime().UTC()
	item.UpdatedAt = &at
	raw, err := read(r, entry, l.limits.File*MB)
	if err != nil {
		return item, nil, err
	}
	item.Description, err = describe(name, raw)
	item.Valid = err == nil
	return item, m, err
}
func (l *Library) info(ctx context.Context, name string) (Info, error) {
	item := Info{Name: name, Issues: []string{}}
	r, err := l.open(name)
	if err != nil {
		return item, err
	}
	defer r.Close()
	item, _, err = l.inspect(ctx, name, r)
	if err != nil {
		item.Issues = append(item.Issues, Public(err).Message)
	}
	return item, ctx.Err()
}
func (l *Library) Info(ctx context.Context, name string) (Info, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.info(ctx, name)
}
func (l *Library) List(ctx context.Context, q string, offset, limit int) ([]Info, int, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	dirs, err := fs.ReadDir(l.root.FS(), ".")
	if err != nil {
		return nil, 0, err
	}
	q = strings.ToLower(q)
	out := []Info{}
	total := 0
	for _, d := range dirs {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		if ignored(d.Name()) || d.Type().IsRegular() {
			continue
		}
		item, err := l.info(ctx, d.Name())
		if err != nil {
			item.Issues = []string{Public(err).Message}
		}
		if !strings.Contains(strings.ToLower(item.Name+" "+item.Description), q) {
			continue
		}
		if total >= offset && (limit == 0 || len(out) < limit) {
			out = append(out, item)
		}
		total++
	}
	return out, total, ctx.Err()
}
func (l *Library) Tree(ctx context.Context, name string) ([]Node, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	r, err := l.open(name)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	m, err := l.scan(ctx, r)
	if err != nil {
		return nil, err
	}
	return m.tree(), nil
}

func openFile(r *os.Root, p string, max int64) (*os.File, fs.FileInfo, error) {
	st, err := check(r, p)
	if err != nil {
		return nil, nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, nil, unsafePath
	}
	if st.Size() > max {
		return nil, nil, large("文件大小超限")
	}
	f, err := r.Open(p)
	if err != nil {
		return nil, nil, err
	}
	actual, err := f.Stat()
	if err != nil || !actual.Mode().IsRegular() || !os.SameFile(st, actual) || multipleLinks(f, actual) {
		f.Close()
		return nil, nil, unsafePath
	}
	return f, st, nil
}
func read(r *os.Root, p string, max int64) ([]byte, error) {
	f, st, err := openFile(r, p, max)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) != st.Size() {
		return nil, changed
	}
	return b, nil
}

// selected runs under the library read lock. Close each child before moving on.
func (l *Library) selected(ctx context.Context, names []string, visit func(string, *os.Root, *manifest) error) error {
	seen := map[string]bool{}
	var total int64
	for _, name := range names {
		if !ValidName(name) || seen[name] {
			return invalid("Skill 名称无效或重复")
		}
		seen[name] = true
		err := func() error {
			r, err := l.open(name)
			if err != nil {
				return err
			}
			defer r.Close()
			_, m, err := l.inspect(ctx, name, r)
			if err != nil {
				return err
			}
			total += m.total
			if total > l.limits.Assembly*MB {
				return large("本次 Skill 装配总容量超限")
			}
			if visit != nil {
				return visit(name, r, m)
			}
			return nil
		}()
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return err
			}
			e := *Public(err)
			e.Message = name + "：" + e.Message
			return &e
		}
	}
	return nil
}
