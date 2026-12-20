package skill

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path"
	"strings"
)

// Bound archive headers too: thousands of tiny or empty files must not be
// able to bypass a Run's byte limit by accumulating unlimited TAR metadata.
type bounded struct {
	bytes.Buffer
	max int64
}

func (b *bounded) Write(p []byte) (int, error) {
	if int64(len(p))+int64(b.Len()) > b.max {
		return 0, large("Skill 归档体积超限")
	}
	return b.Buffer.Write(p)
}
func (l *Library) ZIPLimit() int64 { return (l.limits.Total + 4) * MB }

func (l *Library) Pack(ctx context.Context, names []string) ([]byte, error) {
	if len(names) == 0 {
		return nil, nil
	}
	if l == nil {
		return nil, invalid("Skill 目录不可用")
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := &bounded{max: (l.limits.Assembly + 16) * MB}
	w := tar.NewWriter(out)
	err := l.selected(ctx, names, func(name string, r *os.Root, m *manifest) error {
		if err := w.WriteHeader(&tar.Header{Name: name + "/", Typeflag: tar.TypeDir, Mode: 0555}); err != nil {
			return err
		}
		return l.archive(ctx, r, m, func(p string, size int64, dir bool) (io.Writer, error) {
			h := &tar.Header{Name: name + "/" + p, Typeflag: tar.TypeReg, Size: size, Mode: 0444}
			if dir {
				h.Name += "/"
				h.Typeflag = tar.TypeDir
				h.Mode = 0555
				h.Size = 0
			}
			return w, w.WriteHeader(h)
		})
	})
	if err != nil {
		return nil, err
	}
	if err = w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
func (l *Library) Export(ctx context.Context, name string) ([]byte, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := &bounded{max: l.ZIPLimit()}
	w := zip.NewWriter(out)
	err := l.selected(ctx, []string{name}, func(name string, r *os.Root, m *manifest) error {
		return l.archive(ctx, r, m, func(p string, _ int64, dir bool) (io.Writer, error) {
			if dir {
				p += "/"
			}
			return w.Create(name + "/" + p)
		})
	})
	if err != nil {
		return nil, err
	}
	if err = w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
func (l *Library) archive(ctx context.Context, r *os.Root, m *manifest, header func(string, int64, bool) (io.Writer, error)) error {
	for _, p := range m.paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		st := m.files[p]
		dst, err := header(p, st.Size(), st.IsDir())
		if err != nil {
			return err
		}
		if st.IsDir() {
			continue
		}
		f, before, err := openFile(r, p, l.limits.File*MB)
		if err != nil {
			return err
		}
		if !os.SameFile(st, before) || st.Size() != before.Size() {
			f.Close()
			return changed
		}
		n, err := io.Copy(dst, io.LimitReader(f, st.Size()+1))
		f.Close()
		if err != nil {
			return err
		}
		if n != st.Size() {
			return changed
		}
	}
	after, err := l.scan(ctx, r)
	if err != nil {
		return err
	}
	if !m.unchanged(after) {
		return changed
	}
	return nil
}

func (l *Library) Import(ctx context.Context, filename string, data []byte) (Info, error) {
	var zero Info
	if filename == entry {
		if int64(len(data)) > l.limits.Edit*MB {
			return zero, large("在线编辑文件超限")
		}
		name, _, err := parse(data)
		if err != nil {
			return zero, err
		}
		return l.create(ctx, name, func(r *os.Root) error { return r.WriteFile(entry, data, 0600) })
	}
	if !strings.EqualFold(path.Ext(filename), ".zip") {
		return zero, invalid("请上传单个 ZIP 或 SKILL.md")
	}
	if int64(len(data)) > l.ZIPLimit() {
		return zero, large("ZIP 体积超限")
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return zero, invalid("ZIP 格式无效")
	}
	if len(z.File) > maxEntries+1 {
		return zero, large("ZIP 条目过多")
	}
	var main *zip.File
	var prefix string
	for _, f := range z.File {
		if f.NonUTF8 || (!f.Mode().IsRegular() && !f.Mode().IsDir()) || f.Flags&1 != 0 {
			return zero, unsafePath
		}
		if path.Base(f.Name) == entry {
			if main != nil || f.Mode().IsDir() {
				return zero, invalid("每次只能导入一个 Skill")
			}
			main = f
			prefix = strings.TrimSuffix(f.Name, entry)
			if prefix != "" && !ValidName(strings.TrimSuffix(prefix, "/")) {
				return zero, unsafePath
			}
		}
	}
	if main == nil {
		return zero, invalid("ZIP 缺少 SKILL.md")
	}
	b, err := zipBytes(main, l.limits.File*MB)
	if err != nil {
		return zero, err
	}
	name, _, err := parse(b)
	if err != nil {
		return zero, err
	}
	if prefix != "" && prefix != name+"/" {
		return zero, invalid("ZIP 目录名与 name 不一致")
	}
	return l.create(ctx, name, func(r *os.Root) error {
		seen := map[string]bool{}
		var total int64
		files := 0
		for _, f := range z.File {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !strings.HasPrefix(f.Name, prefix) {
				return unsafePath
			}
			p := strings.TrimSuffix(strings.TrimPrefix(f.Name, prefix), "/")
			key := strings.ToLower(p)
			if seen[key] {
				return invalid("ZIP 存在重复路径")
			}
			seen[key] = true
			if prefix != "" && f.Name == prefix && f.Mode().IsDir() {
				continue
			}
			if !ValidPath(p) {
				return unsafePath
			}
			if f.Mode().IsDir() {
				if f.UncompressedSize64 != 0 || strings.Count(p, "/") >= maxDepth {
					return unsafePath
				}
				if err := r.MkdirAll(p, 0700); err != nil {
					return err
				}
				continue
			}
			files++
			if files > maxFiles {
				return large("单个 Skill 最多 200 个文件")
			}
			raw, err := zipBytes(f, min(l.limits.File*MB, l.limits.Total*MB-total))
			if err != nil {
				return err
			}
			total += int64(len(raw))
			if dir := path.Dir(p); dir != "." {
				if err := r.MkdirAll(dir, 0700); err != nil {
					return err
				}
			}
			file, err := r.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return err
			}
			_, err = file.Write(raw)
			closed := file.Close()
			if err != nil {
				return err
			}
			if closed != nil {
				return closed
			}
		}
		return nil
	})
}
func zipBytes(f *zip.File, limit int64) ([]byte, error) {
	if f.UncompressedSize64 > uint64(limit) {
		return nil, large("ZIP 解压大小超限")
	}
	reader, err := f.Open()
	if err != nil {
		return nil, invalid("无法打开 ZIP 条目")
	}
	defer reader.Close()
	raw, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if int64(len(raw)) > limit {
		return nil, large("ZIP 解压大小超限")
	}
	if err != nil || uint64(len(raw)) != f.UncompressedSize64 {
		return nil, invalid("ZIP 内容损坏")
	}
	return raw, nil
}
