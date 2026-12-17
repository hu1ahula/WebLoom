package api

import (
	"strings"
	"time"
	"unicode/utf8"

	"crawler/control-plane/internal/store"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func keyword(c *gin.Context) (string, bool) {
	text := strings.TrimSpace(c.Query("q"))
	if !utf8.ValidString(text) || utf8.RuneCountInString(text) > 200 || strings.ContainsRune(text, 0) {
		respond(c, 0, nil, store.Invalid("搜索关键词无效或超过 200 字"))
		return "", false
	}
	return text, true
}

func timeRange(c *gin.Context) (since, until *time.Time, ok bool) {
	for name, dest := range map[string]**time.Time{"from": &since, "to": &until} {
		if raw := c.Query(name); raw != "" {
			at, err := time.Parse(time.RFC3339Nano, raw)
			if err != nil || at.Year() < 1 {
				respond(c, 0, nil, store.Invalid("时间须为带时区的 RFC3339 格式"))
				return
			}
			*dest = &at
		}
	}
	if since != nil && until != nil && !since.Before(*until) {
		respond(c, 0, nil, store.Invalid("起始时间须早于结束时间"))
		return
	}
	return since, until, true
}

func (s server) data(g *gin.RouterGroup) {
	base := g.Group("/datasets/:id/records")
	base.GET("", s.records)
	base.GET("/tasks", s.records)
	base.GET("/runs", s.records)
	base.GET("/export", s.records)
}

func (s server) records(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	key, ok := id(c)
	if !ok {
		return
	}
	query, ok := keyword(c)
	if !ok {
		return
	}
	p := store.ListRecordsParams{DatasetID: key, Search: query}
	for name, dest := range map[string]*pgtype.UUID{"taskId": &p.TaskID, "runId": &p.RunID} {
		if raw := c.Query(name); raw != "" {
			v, err := uuid.Parse(raw)
			if err != nil || v == uuid.Nil {
				respond(c, 0, nil, store.Invalid("无效的 "+name))
				return
			}
			*dest = pgtype.UUID{Bytes: v, Valid: true}
		}
	}
	if p.Since, p.Until, ok = timeRange(c); !ok {
		return
	}
	route := c.FullPath()
	export := strings.HasSuffix(route, "/export")
	if !export || c.Query("scope") == "page" {
		if p.PageSize, p.PageOffset, ok = page(c); !ok {
			return
		}
	}
	ctx := c.Request.Context()
	switch {
	case strings.HasSuffix(route, "/tasks"):
		tasks, err := s.q.RecordTasks(ctx, store.RecordTasksParams{DatasetID: key, Limit: p.PageSize, Offset: p.PageOffset, Search: query})
		respond(c, 200, tasks, err)
	case strings.HasSuffix(route, "/runs"):
		runs, err := s.q.RecordRuns(ctx, store.RecordRunsParams{DatasetID: key, TaskID: p.TaskID, Limit: p.PageSize, Offset: p.PageOffset, Search: query})
		respond(c, 200, runs, err)
	default:
		ds, err := s.q.GetDataset(ctx, key)
		if err != nil {
			respond(c, 0, nil, err)
			return
		}
		if export {
			s.exportRecords(c, ds, p)
			return
		}
		total, err := s.q.CountRecords(ctx, store.CountRecordsParams{DatasetID: key, TaskID: p.TaskID, RunID: p.RunID, Search: query, Since: p.Since, Until: p.Until})
		if err != nil {
			respond(c, 0, nil, err)
			return
		}
		rows, err := s.q.ListRecords(ctx, p)
		respond(c, 200, gin.H{"total": total, "items": rows}, err)
	}
}
