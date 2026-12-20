package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	platform "crawler/control-plane/internal"
	"crawler/control-plane/internal/dataset"
	"crawler/control-plane/internal/run"
	"crawler/control-plane/internal/store"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type server struct {
	q      *store.Queries
	config platform.Config
	events *run.Events
}

type Check func(context.Context) error

func Router(cfg platform.Config, q *store.Queries, checks ...Check) http.Handler {
	return WithEvents(cfg, q, run.NewEvents(cfg), checks...)
}
func WithEvents(cfg platform.Config, q *store.Queries, events *run.Events, checks ...Check) http.Handler {
	s := server{q, cfg, events}
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.SetTrustedProxies(nil)
	router.Use(func(c *gin.Context) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler || c.Writer.Written() {
					panic(http.ErrAbortHandler)
				}
				slog.Error("请求处理异常", "route", c.FullPath())
				c.AbortWithStatusJSON(500, gin.H{"error": "请求处理异常"})
			}
		}()
		if c.FullPath() == "/api/runs/:id/stream" {
			c.Next()
			return
		}
		timeout := 15 * time.Second
		if c.FullPath() == "/api/datasets/:id/records/export" {
			timeout = 10 * time.Minute
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	router.GET("/healthz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer cancel()
		for _, check := range checks {
			if check(ctx) != nil {
				c.JSON(503, gin.H{"status": "unavailable"})
				return
			}
		}
		c.JSON(200, gin.H{"status": "ok"})
	})
	g := router.Group("/api", func(c *gin.Context) { c.Header("Cache-Control", "no-store") })
	registerAuth(g, cfg.Auth)
	s.overview(g)
	s.datasets(g)
	s.data(g)
	s.skills(g)
	s.tasks(g)
	s.runs(g)
	s.monitoring(g)
	// Prevent other websites from triggering writes to the local development API.
	return http.NewCrossOriginProtection().Handler(router)
}

func respond(c *gin.Context, status int, v any, err error) {
	if err == nil {
		c.JSON(status, v)
		return
	}
	var invalid store.Invalid
	var pg *pgconn.PgError
	code, msg := 500, "服务内部错误"
	switch {
	case errors.As(err, &invalid):
		code, msg = 400, invalid.Error()
	case errors.Is(err, pgx.ErrNoRows):
		code, msg = 404, "指定记录不存在"
	case errors.Is(err, dataset.ErrInUse), errors.Is(err, run.ErrChanged), errors.Is(err, run.ErrState):
		code, msg = 409, err.Error()
	case errors.As(err, &pg) && (pg.Code == "23505" || pg.Code == "23503"):
		code, msg = 409, "记录冲突或关联无效"
	case errors.Is(err, context.DeadlineExceeded):
		code, msg = 504, "请求超时"
	default:
		sqlstate := ""
		if pg != nil {
			sqlstate = pg.Code
		}
		slog.Error("请求处理失败", "route", c.FullPath(), "sqlstate", sqlstate)
	}
	c.JSON(code, gin.H{"error": msg})
}
func body(c *gin.Context, in any) bool {
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20))
	d.DisallowUnknownFields()
	if d.Decode(in) != nil || d.Decode(new(any)) != io.EOF {
		c.JSON(400, gin.H{"error": "请求应为单个 JSON 对象，字段和类型须符合定义，最大 1 MiB"})
		return false
	}
	return true
}
func id(c *gin.Context) (uuid.UUID, bool) {
	v, err := uuid.Parse(c.Param("id"))
	if err != nil || v == uuid.Nil {
		c.JSON(400, gin.H{"error": "无效的 UUID"})
		return uuid.Nil, false
	}
	return v, true
}
func number(c *gin.Context, key, def string, min, max int32) (int32, bool) {
	n, err := strconv.ParseInt(c.DefaultQuery(key, def), 10, 32)
	if err != nil || n < int64(min) || n > int64(max) {
		c.JSON(400, gin.H{"error": "查询参数无效: " + key})
		return 0, false
	}
	return int32(n), true
}
func page(c *gin.Context) (int32, int32, bool) {
	n, ok := number(c, "limit", "20", 1, 100)
	if !ok {
		return 0, 0, false
	}
	offset, ok := number(c, "offset", "0", 0, 1<<31-1)
	return n, offset, ok
}
