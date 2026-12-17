package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"crawler/control-plane/internal/store"
	"github.com/gin-gonic/gin"
)

// The append-only journal is the replay buffer. Each subscriber owns a file
// cursor and a bounded read buffer, never a queue on the Docker reader.
func (s server) stream(c *gin.Context, r store.TaskRun) {
	last := int64(0)
	if raw := c.GetHeader("Last-Event-ID"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			respond(c, 0, nil, store.Invalid("Last-Event-ID 无效"))
			return
		}
		last = n
	}
	ctx := c.Request.Context()
	controller := http.NewResponseController(c.Writer)
	c.Header("Content-Type", "text/event-stream")
	c.Header("X-Accel-Buffering", "no")
	send := func(data string) bool {
		if ctx.Err() != nil {
			return false
		}
		_ = controller.SetWriteDeadline(time.Now().Add(15 * time.Second))
		if _, err := io.WriteString(c.Writer, data+"\n\n"); err != nil {
			return false
		}
		return controller.Flush() == nil
	}
	status := func() bool { return send(fmt.Sprintf("event: status\ndata: {\"status\":%q}", r.Status)) }
	if r.FinishedAt == nil && !status() {
		return
	}
	var f *os.File
	var rd *bufio.Reader
	var offset int64
	defer func() {
		if f != nil {
			f.Close()
		}
	}()
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	check := time.Now().Add(2 * time.Second)
	heartbeat := time.Now().Add(10 * time.Second)
	for ctx.Err() == nil {
		if f == nil {
			var err error
			f, err = os.Open(filepath.Join(s.folder(r), "events.jsonl"))
			if err == nil {
				rd = bufio.NewReaderSize(f, 1<<20)
			} else if !os.IsNotExist(err) {
				return
			}
		}
		for rd != nil {
			line, err := rd.ReadSlice('\n')
			if err == io.EOF {
				if len(line) > 0 {
					if _, err = f.Seek(offset, io.SeekStart); err != nil {
						return
					}
					rd.Reset(f)
				}
				break
			}
			if err != nil || ctx.Err() != nil {
				return
			}
			offset += int64(len(line))
			var head struct{ Seq int64 }
			if json.Unmarshal(line, &head) != nil || head.Seq <= last {
				continue
			}
			if !send(fmt.Sprintf("id: %d\nevent: worker\ndata: %s", head.Seq, line[:len(line)-1])) {
				return
			}
			last = head.Seq
		}
		if r.FinishedAt != nil {
			status()
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if time.Now().After(check) {
			op, cancel := context.WithTimeout(ctx, 4*time.Second)
			next, err := s.q.RunStatus(op, r.ID)
			cancel()
			if err != nil {
				return
			}
			check = time.Now().Add(2 * time.Second)
			if next != r.Status {
				r.Status = next
				switch next {
				case "completed", "failed", "cancelled", "timeout":
					now := time.Now()
					r.FinishedAt = &now
				default:
					if !status() {
						return
					}
				}
			}
		}
		if time.Now().After(heartbeat) {
			if !send(": keep-alive") {
				return
			}
			heartbeat = time.Now().Add(10 * time.Second)
		}
	}
}
