package api

import (
	"crawler/control-plane/internal/dataset"
	"crawler/control-plane/internal/store"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s server) datasets(g *gin.RouterGroup) {
	save := func(c *gin.Context) {
		var key uuid.UUID
		if c.Param("id") != "" {
			var ok bool
			key, ok = id(c)
			if !ok {
				return
			}
		}
		var in dataset.Input
		if !body(c, &in) {
			return
		}
		status := 201
		if key != uuid.Nil {
			status = 200
		}
		v, err := dataset.Save(c.Request.Context(), s.q, key, in)
		respond(c, status, v, err)
	}
	g.POST("/datasets", save)
	g.PUT("/datasets/:id", save)
	g.GET("/datasets", func(c *gin.Context) {
		limit, offset, ok := page(c)
		if !ok {
			return
		}
		search, ok := keyword(c)
		if !ok {
			return
		}
		v, err := s.q.ListDatasets(c.Request.Context(), store.ListDatasetsParams{Limit: limit, Offset: offset, Search: search})
		respond(c, 200, v, err)
	})
	g.GET("/datasets/:id", func(c *gin.Context) {
		key, ok := id(c)
		if !ok {
			return
		}
		if _, present := c.GetQuery("version"); present {
			respond(c, 0, nil, store.Invalid("数据集已取消版本，请直接使用数据集 ID"))
			return
		}
		rows, err := s.q.ListDatasets(c.Request.Context(), store.ListDatasetsParams{Limit: 1, FilterID: pgtype.UUID{Bytes: key, Valid: true}})
		if err == nil && len(rows) == 0 {
			err = pgx.ErrNoRows
		}
		if err != nil {
			respond(c, 0, nil, err)
			return
		}
		respond(c, 200, rows[0], nil)
	})
	g.GET("/datasets/:id/tasks", func(c *gin.Context) {
		key, ok := id(c)
		if !ok {
			return
		}
		limit, offset, ok := page(c)
		if !ok {
			return
		}
		v, err := s.q.DatasetTasks(c.Request.Context(), store.DatasetTasksParams{DatasetID: key, Limit: limit, Offset: offset})
		respond(c, 200, v, err)
	})
	g.DELETE("/datasets/:id", func(c *gin.Context) {
		key, ok := id(c)
		if !ok {
			return
		}
		err := dataset.Delete(c.Request.Context(), s.q, key)
		respond(c, 200, gin.H{"deleted": true}, err)
	})
}
