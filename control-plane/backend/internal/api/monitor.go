package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"crawler/control-plane/internal/store"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

func (s server) monitoring(g *gin.RouterGroup) {
	for route, handler := range map[string]func(*gin.Context, store.TaskRun){
		"progress": func(c *gin.Context, r store.TaskRun) { c.JSON(200, s.events.Snapshot(r)) },
		"events":   s.lines, "session": s.lines, "stream": s.stream, "artifacts": s.artifacts, "artifacts/:file": s.artifacts,
	} {
		g.GET("/runs/:id/"+route, func(c *gin.Context) {
			key, ok := id(c)
			if !ok {
				return
			}
			ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
			defer cancel()
			r, err := s.q.GetRun(ctx, key)
			if err != nil {
				respond(c, 0, nil, err)
				return
			}
			c.Header("Cache-Control", "no-store")
			handler(c, r)
		})
	}
}

func (s server) folder(r store.TaskRun) string {
	return filepath.Join(s.config.Docker.RunsDir, r.ID.String())
}

// Read-only projections. Do not expose raw prompts, tool arguments, reasoning,
// custom storage entries or provider metadata through the session endpoint.
func (s server) message(line []byte) any {
	var m struct {
		Type    string
		Message struct {
			Role, ToolName, StopReason string
			IsError                    bool
			Content                    []struct{ Type, Text string }
		}
	}
	if json.Unmarshal(line, &m) != nil || m.Type != "message" {
		return nil
	}
	v := m.Message
	switch v.Role {
	case "user", "assistant", "toolResult":
	default:
		return nil
	}
	out := gin.H{"role": v.Role}
	if v.Role == "assistant" {
		for _, part := range v.Content {
			if part.Type == "text" {
				out["text"] = excerpt(s.events.Redact(part.Text))
				break
			}
		}
		out["stopReason"] = s.events.Redact(v.StopReason)
	}
	if v.Role == "toolResult" {
		out["tool"] = s.events.Redact(v.ToolName)
		out["isError"] = v.IsError
	}
	return out
}
func excerpt(v string) string {
	if len(v) <= 2048 {
		return v
	}
	v = v[:2048]
	for !utf8.ValidString(v) {
		v = v[:len(v)-1]
	}
	return v + "…"
}
func (s server) lines(c *gin.Context, r store.TaskRun) {
	limit, offset, ok := page(c)
	if !ok {
		return
	}
	session := strings.HasSuffix(c.FullPath(), "/session")
	name := "events.jsonl"
	if session {
		name = "session.jsonl"
		if r.FinishedAt == nil {
			respond(c, 0, nil, pgx.ErrNoRows)
			return
		}
	}
	out := make([]any, 0, limit)
	f, err := os.Open(filepath.Join(s.folder(r), name))
	if os.IsNotExist(err) {
		if session {
			respond(c, 0, nil, pgx.ErrNoRows)
		} else {
			c.JSON(200, out)
		}
		return
	}
	if err != nil {
		respond(c, 0, nil, err)
		return
	}
	defer f.Close()
	rd := bufio.NewReaderSize(f, 1<<20)
	for len(out) < int(limit) {
		if c.Request.Context().Err() != nil {
			return
		}
		line, err := rd.ReadSlice('\n')
		if err == io.EOF {
			break
		}
		var v any
		if err == bufio.ErrBufferFull && session {
			for err == bufio.ErrBufferFull {
				_, err = rd.ReadSlice('\n')
			}
			if err == io.EOF {
				break
			}
			v = gin.H{"truncated": true}
		} else if err == nil {
			if session {
				v = s.message(line)
			} else if json.Valid(line) {
				v = json.RawMessage(append([]byte(nil), line...))
			}
		}
		if err != nil {
			respond(c, 0, nil, err)
			return
		}
		if v == nil {
			continue
		}
		if offset > 0 {
			offset--
			continue
		}
		out = append(out, v)
	}
	c.JSON(200, out)
}

var fileName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}\.(txt|html)$`)

func artifactPath(name string) string {
	switch name {
	case "task.json", "result.json", "records.jsonl", "events.jsonl":
		return name
	}
	if fileName.MatchString(name) && filepath.IsLocal(name) {
		return filepath.Join("artifacts", name)
	}
	return ""
}
func (s server) artifacts(c *gin.Context, r store.TaskRun) {
	root, err := os.OpenRoot(s.folder(r))
	if os.IsNotExist(err) && c.Param("file") == "" {
		c.JSON(200, []any{})
		return
	}
	if err != nil {
		respond(c, 0, nil, pgx.ErrNoRows)
		return
	}
	defer root.Close()
	valid := func(name string) (os.FileInfo, bool) {
		p := artifactPath(name)
		if p == "" || (r.FinishedAt == nil && name != "events.jsonl") {
			return nil, false
		}
		if filepath.Dir(p) != "." {
			d, err := root.Lstat("artifacts")
			if err != nil || !d.IsDir() {
				return nil, false
			}
		}
		st, err := root.Lstat(p)
		return st, err == nil && st.Mode().IsRegular()
	}
	if name := c.Param("file"); name != "" {
		st, ok := valid(name)
		if !ok {
			respond(c, 0, nil, pgx.ErrNoRows)
			return
		}
		f, err := root.Open(artifactPath(name))
		if err != nil {
			respond(c, 0, nil, err)
			return
		}
		defer f.Close()
		c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
		c.Header("Content-Type", "application/octet-stream")
		c.Header("X-Content-Type-Options", "nosniff")
		http.ServeContent(c.Writer, c.Request, name, st.ModTime(), f)
		return
	}
	out := []gin.H{}
	for _, dir := range []string{".", "artifacts"} {
		if st, e := root.Lstat(dir); e != nil || !st.IsDir() {
			continue
		}
		f, e := root.Open(dir)
		if e != nil {
			respond(c, 0, nil, e)
			return
		}
		entries, e := f.ReadDir(-1)
		f.Close()
		if e != nil && !errors.Is(e, io.EOF) {
			respond(c, 0, nil, e)
			return
		}
		for _, entry := range entries {
			name := entry.Name()
			if filepath.Dir(artifactPath(name)) != dir {
				continue
			}
			if st, ok := valid(name); ok {
				out = append(out, gin.H{"name": name, "size": st.Size()})
			}
		}
	}
	c.JSON(200, out)
}
