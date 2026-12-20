package api

import (
	"encoding/json"
	"time"

	"crawler/control-plane/internal/run"
	"crawler/control-plane/internal/store"
	"crawler/control-plane/internal/task"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s server) tasks(g *gin.RouterGroup) {
	type view struct {
		store.Task
		NextRunAt *time.Time `json:"nextRunAt"`
	}
	show := func(t store.Task) view { return view{t, task.Next(s.config, t, time.Now())} }
	for path, enabled := range map[string]bool{"enable": true, "disable": false} {
		g.POST("/tasks/:id/"+path, func(c *gin.Context) {
			key, ok := id(c)
			if !ok {
				return
			}
			v, err := s.q.SetTaskEnabled(c.Request.Context(), store.SetTaskEnabledParams{ID: key, Enabled: enabled})
			respond(c, 200, show(v), err)
		})
	}
	save := func(c *gin.Context) {
		var key uuid.UUID
		status := 201
		if c.Param("id") != "" {
			var ok bool
			key, ok = id(c)
			if !ok {
				return
			}
			status = 200
		}
		var in task.Input
		if !body(c, &in) {
			return
		}
		v, err := task.Save(c.Request.Context(), s.q, s.config, key, in)
		respond(c, status, show(v), err)
	}
	g.POST("/tasks", save)
	g.PUT("/tasks/:id", save)
	g.GET("/task-options", func(c *gin.Context) {
		loc, err := s.config.Scheduler.Location()
		if err != nil {
			respond(c, 0, nil, err)
			return
		}
		models := make([]gin.H, len(s.config.Models))
		for i, model := range s.config.Models {
			models[i] = gin.H{"id": model.ID}
		}
		environment := make([]gin.H, len(s.config.Environment))
		for i, v := range s.config.Environment {
			environment[i] = gin.H{"name": v.Name, "description": v.Description}
		}
		c.JSON(200, gin.H{"models": models, "environment": environment, "scheduler": gin.H{
			"cronEnabled": s.config.Scheduler.CronEnabled, "timezone": loc.String(),
		}})
	})
	g.GET("/tasks", func(c *gin.Context) {
		limit, offset, ok := page(c)
		if !ok {
			return
		}
		search, ok := keyword(c)
		if !ok {
			return
		}
		p := store.ListTasksParams{Limit: limit, Offset: offset, Search: search, ScheduleType: c.Query("scheduleType")}
		switch p.ScheduleType {
		case "", "manual", "scheduled", "paused":
		default:
			respond(c, 0, nil, store.Invalid("无效的调度方式"))
			return
		}
		if raw := c.Query("datasetId"); raw != "" {
			key, err := uuid.Parse(raw)
			if err != nil || key == uuid.Nil {
				respond(c, 0, nil, store.Invalid("无效的 datasetId"))
				return
			}
			p.FilterDataset.Bytes, p.FilterDataset.Valid = key, true
		}
		v, err := s.q.ListTasks(c.Request.Context(), p)
		type item struct {
			view
			DatasetName string          `json:"datasetName"`
			TotalCount  int64           `json:"totalCount"`
			LatestRun   json.RawMessage `json:"latestRun"`
		}
		out := make([]item, len(v))
		for i, r := range v {
			out[i] = item{show(r.Task), r.DatasetName, r.TotalCount, r.LatestRun}
		}
		respond(c, 200, out, err)
	})
	g.GET("/tasks/:id", func(c *gin.Context) {
		key, ok := id(c)
		if !ok {
			return
		}
		v, err := s.q.GetTask(c.Request.Context(), key)
		respond(c, 200, show(v), err)
	})
	g.DELETE("/tasks/:id", func(c *gin.Context) {
		key, ok := id(c)
		if !ok {
			return
		}
		n, err := s.q.DeleteTask(c.Request.Context(), key)
		if n == 0 && err == nil {
			err = pgx.ErrNoRows
		}
		respond(c, 200, gin.H{"deleted": true}, err)
	})
	g.POST("/tasks/:id/run", func(c *gin.Context) {
		key, ok := id(c)
		if !ok {
			return
		}
		v, err := run.Create(c.Request.Context(), s.q, s.config, key)
		respond(c, 202, gin.H{"runId": v.ID, "status": v.Status}, err)
	})
}
