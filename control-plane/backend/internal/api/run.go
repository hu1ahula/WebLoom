package api

import (
	"errors"

	"crawler/control-plane/internal/run"
	"crawler/control-plane/internal/store"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

func (s server) runs(g *gin.RouterGroup) {
	list := func(c *gin.Context) {
		limit, offset, ok := page(c)
		if !ok {
			return
		}
		search, ok := keyword(c)
		if !ok {
			return
		}
		p := store.ListRunsParams{Limit: limit, Offset: offset, FilterStatus: c.Query("status"),
			Search: search, Trigger: c.Query("triggerType")}
		switch p.Trigger {
		case "", "manual", "scheduled", "api":
		default:
			respond(c, 0, nil, store.Invalid("无效的触发方式"))
			return
		}
		if p.Since, p.Until, ok = timeRange(c); !ok {
			return
		}
		switch p.FilterStatus {
		case "", "queued", "starting", "running", "cancelling", "completed", "failed", "cancelled", "timeout":
		default:
			respond(c, 0, nil, store.Invalid("无效的执行状态"))
			return
		}
		switch c.Query("timeField") {
		case "", "createdAt":
		case "finishedAt":
			p.FinishedSince, p.FinishedUntil = p.Since, p.Until
			p.Since, p.Until = nil, nil
		default:
			respond(c, 0, nil, store.Invalid("无效的时间字段"))
			return
		}
		if c.Param("id") != "" {
			key, ok := id(c)
			if !ok {
				return
			}
			p.FilterTask.Bytes = key
			p.FilterTask.Valid = true
		}
		rows, err := s.q.ListRuns(c.Request.Context(), p)
		type item struct {
			store.ListRunsRow
			Progress *run.Progress `json:"progress,omitempty"`
		}
		out := make([]item, len(rows))
		for i, r := range rows {
			out[i].ListRunsRow = r
			if r.FinishedAt == nil {
				if live, ok := s.events.Live(r.ID); ok && live.Seq > 0 {
					live.RunID, live.Status = r.ID, r.Status
					out[i].Progress = &live
				}
			}
		}
		c.Header("Cache-Control", "no-store")
		respond(c, 200, out, err)
	}
	transition := func(c *gin.Context, v any, err error) {
		if errors.Is(err, pgx.ErrNoRows) {
			key, _ := id(c)
			if _, err = s.q.RunStatus(c.Request.Context(), key); err == nil {
				err = run.ErrState
			}
		}
		respond(c, 200, v, err)
	}
	g.POST("/runs/:id/cancel", func(c *gin.Context) {
		key, ok := id(c)
		if !ok {
			return
		}
		status, err := s.q.CancelRun(c.Request.Context(), key)
		transition(c, gin.H{"runId": key, "status": status}, err)
	})
	g.PATCH("/runs/:id/priority", func(c *gin.Context) {
		key, ok := id(c)
		if !ok {
			return
		}
		var in struct {
			Priority *int32 `json:"priority"`
		}
		if !body(c, &in) {
			return
		}
		if in.Priority == nil {
			respond(c, 0, nil, store.Invalid("缺少 priority"))
			return
		}
		p, err := s.q.SetPriority(c.Request.Context(), store.SetPriorityParams{ID: key, Priority: *in.Priority})
		transition(c, gin.H{"runId": key, "priority": p}, err)
	})
	g.POST("/runs/:id/rerun", func(c *gin.Context) {
		key, ok := id(c)
		if !ok {
			return
		}
		ctx := c.Request.Context()
		old, err := s.q.GetRun(ctx, key)
		if err != nil {
			respond(c, 0, nil, err)
			return
		}
		if old.FinishedAt == nil {
			respond(c, 0, nil, run.ErrState)
			return
		}
		v, err := run.Create(ctx, s.q, s.config, old.TaskID)
		respond(c, 202, gin.H{"runId": v.ID, "status": v.Status}, err)
	})
	g.GET("/runs", list)
	g.GET("/tasks/:id/runs", list)
	g.GET("/runs/:id/records", func(c *gin.Context) {
		key, ok := id(c)
		if !ok {
			return
		}
		limit, offset, ok := page(c)
		if !ok {
			return
		}
		ctx := c.Request.Context()
		if _, err := s.q.RunStatus(ctx, key); err != nil {
			respond(c, 0, nil, err)
			return
		}
		total, err := s.q.CountRunRecords(ctx, key)
		if err != nil {
			respond(c, 0, nil, err)
			return
		}
		rows, err := s.q.ListRunRecords(ctx, store.ListRunRecordsParams{RunID: key, Limit: limit, Offset: offset})
		c.Header("Cache-Control", "no-store")
		respond(c, 200, gin.H{"total": total, "items": rows}, err)
	})
	g.GET("/runs/:id", func(c *gin.Context) {
		key, ok := id(c)
		if !ok {
			return
		}
		v, err := s.q.GetRun(c.Request.Context(), key)
		c.Header("Cache-Control", "no-store")
		respond(c, 200, v, err)
	})
}
