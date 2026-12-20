package skill

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
)

type Document struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Hash    string `json:"hash"`
	Size    int    `json:"size"`
}

func hash(b []byte) string                 { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func document(p string, b []byte) Document { return Document{p, string(b), hash(b), len(b)} }

func (l *Library) Get(name, p string, edit bool) ([]byte, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	r, err := l.open(name)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	limit := l.limits.File
	if edit {
		limit = l.limits.Edit
	}
	b, err := read(r, p, limit*MB)
	if err != nil {
		return nil, err
	}
	if edit && !text(b) {
		return nil, binaryFile
	}
	return b, nil
}
func (l *Library) Read(name, p string) (Document, error) {
	b, err := l.Get(name, p, true)
	if err != nil {
		return Document{}, err
	}
	return document(p, b), nil
}
func absent(r *os.Root, p string) error {
	_, err := r.Lstat(p)
	if err == nil {
		return fs.ErrExist
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
func destination(r *os.Root, p string, dir bool) error {
	if !ValidPath(p) || (dir && strings.Count(p, "/") >= maxDepth) || (strings.EqualFold(p, entry) && (dir || p != entry)) {
		return unsafePath
	}
	if parent := path.Dir(p); parent != "." {
		st, err := check(r, parent)
		if err != nil {
			return err
		}
		if !st.IsDir() {
			return unsafePath
		}
	}
	return absent(r, p)
}
func (l *Library) mutate(name string, fn func(*os.Root) error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	r, err := l.open(name)
	if err != nil {
		return err
	}
	defer r.Close()
	return fn(r)
}

// Save replaces a file only after its current content has been compared with
// the editor's hash. Upload and create are always exclusive.
func (l *Library) Save(ctx context.Context, name, p, previous string, b []byte) (Document, error) {
	if previous == "" {
		return Document{}, invalid("保存时必须提供原文件 hash")
	}
	if int64(len(b)) > l.limits.Edit*MB {
		return Document{}, large("在线编辑文件超限")
	}
	if !text(b) {
		return Document{}, binaryFile
	}
	err := l.put(ctx, name, p, previous, b)
	if err != nil {
		return Document{}, err
	}
	return document(p, b), nil
}
func (l *Library) Upload(ctx context.Context, name, p string, b []byte) error {
	return l.put(ctx, name, p, "", b)
}
func (l *Library) put(ctx context.Context, name, p, previous string, b []byte) error {
	if !ValidPath(p) {
		return unsafePath
	}
	if int64(len(b)) > l.limits.File*MB {
		return large("文件大小超限")
	}
	if strings.EqualFold(p, entry) {
		if p != entry {
			return unsafePath
		}
		if _, err := describe(name, b); err != nil {
			return err
		}
	}
	return l.mutate(name, func(r *os.Root) error {
		m, err := l.scan(ctx, r)
		if err != nil {
			return err
		}
		if previous == "" {
			if err := destination(r, p, false); err != nil {
				return err
			}
			if m.count >= maxFiles || len(m.paths) >= maxEntries {
				return large("文件数量超限")
			}
			for _, existing := range m.paths {
				if strings.EqualFold(existing, p) {
					return fs.ErrExist
				}
			}
		} else {
			st := m.files[p]
			if st == nil || st.IsDir() {
				return changed
			}
			m.total -= st.Size()
		}
		if m.total+int64(len(b)) > l.limits.Total*MB {
			return large("Skill 总容量超限")
		}
		temp := path.Join(path.Dir(p), ".save-"+rand.Text())
		f, err := r.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer r.Remove(temp)
		_, err = f.Write(b)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if previous == "" {
			return r.Link(temp, p)
		}
		old, err := read(r, p, l.limits.Edit*MB)
		if err != nil {
			return err
		}
		if hash(old) != previous {
			return changed
		}
		if !text(old) {
			return binaryFile
		}
		return r.Rename(temp, p)
	})
}
func (l *Library) CreateNode(ctx context.Context, name, p, kind string) error {
	switch kind {
	case "file":
		var data []byte
		if p == entry {
			data = template(name, "请填写 Skill 的用途和使用场景。")
		}
		return l.Upload(ctx, name, p, data)
	case "directory":
		return l.mutate(name, func(r *os.Root) error {
			if err := destination(r, p, true); err != nil {
				return err
			}
			m, err := l.scan(ctx, r)
			if err != nil {
				return err
			}
			if len(m.paths) >= maxEntries {
				return large("目录条目过多")
			}
			for _, existing := range m.paths {
				if strings.EqualFold(existing, p) {
					return fs.ErrExist
				}
			}
			return r.Mkdir(p, 0700)
		})
	default:
		return invalid("type 必须为 file 或 directory")
	}
}
func (l *Library) RemoveNode(name, p string) error {
	if strings.EqualFold(p, entry) {
		return unsafePath
	}
	return l.mutate(name, func(r *os.Root) error {
		st, err := check(r, p)
		if err != nil {
			return err
		}
		if err = r.Remove(p); err != nil && st.IsDir() {
			return conflict("请先清空子目录")
		}
		return err
	})
}
func (l *Library) Rename(ctx context.Context, name, from, to string) error {
	if strings.EqualFold(from, entry) || strings.EqualFold(to, entry) || strings.HasPrefix(to, from+"/") {
		return unsafePath
	}
	return l.mutate(name, func(r *os.Root) error {
		st, err := check(r, from)
		if err != nil {
			return err
		}
		if err := destination(r, to, st.IsDir()); err != nil {
			return err
		}
		m, err := l.scan(ctx, r)
		if err != nil {
			return err
		}
		if m.files[from] == nil {
			return missing
		}
		for _, p := range m.paths {
			if strings.EqualFold(p, to) {
				return fs.ErrExist
			}
			if strings.HasPrefix(p, from+"/") {
				dest := to + p[len(from):]
				if !ValidPath(dest) || (m.files[p].IsDir() && strings.Count(dest, "/") >= maxDepth) {
					return unsafePath
				}
			}
		}
		return r.Rename(from, to)
	})
}

func template(name, description string) []byte {
	return fmt.Appendf(nil, "---\nname: %q\ndescription: %q\n---\n\n", name, description)
}
func (l *Library) Create(ctx context.Context, name, description string) (Info, error) {
	if strings.TrimSpace(description) == "" {
		return Info{}, invalid("请填写 Skill 描述")
	}
	return l.create(ctx, name, func(r *os.Root) error { return r.WriteFile(entry, template(name, description), 0600) })
}

// Prepare privately on the same volume. The temporary directory is hidden
// from discovery and never addressable through a user-supplied Skill name.
func (l *Library) create(ctx context.Context, name string, fill func(*os.Root) error) (Info, error) {
	var zero Info
	if !ValidName(name) {
		return zero, invalid("Skill 名称无效")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := absent(l.root, name); err != nil {
		return zero, err
	}
	temp := ".import-" + rand.Text()
	if err := l.root.Mkdir(temp, 0700); err != nil {
		return zero, err
	}
	defer l.root.RemoveAll(temp)
	r, err := l.root.OpenRoot(temp)
	if err != nil {
		return zero, err
	}
	if err := fill(r); err != nil {
		r.Close()
		return zero, err
	}
	item, _, err := l.inspect(ctx, name, r)
	r.Close()
	if err != nil {
		return zero, err
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if err := absent(l.root, name); err != nil {
		return zero, err
	}
	if err := l.root.Rename(temp, name); err != nil {
		return zero, err
	}
	return item, nil
}
