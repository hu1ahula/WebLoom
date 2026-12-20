package api

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"

	"crawler/control-plane/internal/skill"
	"github.com/gin-gonic/gin"
)

func skillError(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}
	e := skill.Public(err)
	c.JSON(e.Status, gin.H{"code": e.Code, "error": e.Message})
	return true
}
func skillResult(c *gin.Context, status int, result any, err error) {
	if !skillError(c, err) {
		c.JSON(status, result)
	}
}
func (s server) skills(g *gin.RouterGroup) {
	l := s.config.Library
	group := g.Group("/skills", func(c *gin.Context) {
		if l == nil {
			c.AbortWithStatusJSON(503, gin.H{"error": "Skill 目录不可用", "code": "skill_unavailable"})
		}
	})
	group.GET("", func(c *gin.Context) {
		var limit, offset int32
		if c.Query("all") == "true" {
			if c.Request.URL.Query().Has("limit") || c.Request.URL.Query().Has("offset") {
				c.JSON(400, gin.H{"error": "all=true 不能与分页参数同时使用"})
				return
			}
		} else {
			var ok bool
			limit, offset, ok = page(c)
			if !ok {
				return
			}
		}
		q, ok := keyword(c)
		if !ok {
			return
		}
		items, total, err := l.List(c.Request.Context(), q, int(offset), int(limit))
		skillResult(c, 200, gin.H{"items": items, "total": total}, err)
	})
	group.POST("", func(c *gin.Context) {
		var in struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		}
		if !body(c, &in) {
			return
		}
		v, err := l.Create(c.Request.Context(), in.Name, in.Description)
		skillResult(c, 201, v, err)
	})
	group.POST("/import", func(c *gin.Context) {
		filename, b, ok := skillUpload(c, l.ZIPLimit())
		if !ok {
			return
		}
		item, err := l.Import(c.Request.Context(), filename, b)
		skillResult(c, 201, item, err)
	})
	one := group.Group("/:name")
	one.GET("", func(c *gin.Context) {
		v, err := l.Info(c.Request.Context(), c.Param("name"))
		skillResult(c, 200, v, err)
	})
	one.DELETE("", func(c *gin.Context) {
		err := l.Delete(c.Request.Context(), c.Param("name"), s.q.SkillInUse)
		skillResult(c, 200, gin.H{"deleted": true}, err)
	})
	one.GET("/tree", func(c *gin.Context) {
		v, err := l.Tree(c.Request.Context(), c.Param("name"))
		skillResult(c, 200, v, err)
	})
	one.GET("/files", func(c *gin.Context) {
		v, err := l.Read(c.Param("name"), c.Query("path"))
		skillResult(c, 200, v, err)
	})
	one.POST("/files", func(c *gin.Context) {
		var in struct {
			Path string `json:"path"`
			Type string `json:"type"`
		}
		if !body(c, &in) {
			return
		}
		err := l.CreateNode(c.Request.Context(), c.Param("name"), in.Path, in.Type)
		skillResult(c, 201, in, err)
	})
	one.PUT("/files", func(c *gin.Context) {
		var in struct {
			Path    string  `json:"path"`
			Content *string `json:"content"`
			Hash    string  `json:"hash"`
		}
		// Allow escaped text (up to six JSON bytes per decoded byte). The library
		// checks the decoded length. Keep the normal business API's 1 MiB limit.
		d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, l.Limits().Edit*skill.MB*6+16384))
		d.DisallowUnknownFields()
		err := d.Decode(&in)
		if err == nil {
			err = d.Decode(new(any))
			if err == io.EOF {
				err = nil
			} else if err == nil {
				err = errors.New("extra JSON")
			}
		}
		if err != nil || in.Content == nil {
			skillInputError(c, err, "请提供单个包含 path、content、hash 的 JSON 对象")
			return
		}
		v, err := l.Save(c.Request.Context(), c.Param("name"), in.Path, in.Hash, []byte(*in.Content))
		skillResult(c, 200, v, err)
	})
	one.DELETE("/files", func(c *gin.Context) {
		err := l.RemoveNode(c.Param("name"), c.Query("path"))
		skillResult(c, 200, gin.H{"deleted": true}, err)
	})
	one.POST("/rename", func(c *gin.Context) {
		var in struct {
			From string `json:"from"`
			To   string `json:"to"`
		}
		if !body(c, &in) {
			return
		}
		err := l.Rename(c.Request.Context(), c.Param("name"), in.From, in.To)
		skillResult(c, 200, gin.H{"path": in.To}, err)
	})
	one.POST("/upload", func(c *gin.Context) {
		_, b, ok := skillUpload(c, l.Limits().File*skill.MB)
		if !ok {
			return
		}
		p := c.Query("path")
		err := l.Upload(c.Request.Context(), c.Param("name"), p, b)
		skillResult(c, 201, gin.H{"path": p, "size": len(b)}, err)
	})
	one.GET("/download", func(c *gin.Context) {
		p := c.Query("path")
		b, err := l.Get(c.Param("name"), p, false)
		if !skillError(c, err) {
			skillAttachment(c, path.Base(p), "application/octet-stream", b)
		}
	})
	one.GET("/export", func(c *gin.Context) {
		name := c.Param("name")
		b, err := l.Export(c.Request.Context(), name)
		if !skillError(c, err) {
			skillAttachment(c, name+".zip", "application/zip", b)
		}
	})
}
func skillAttachment(c *gin.Context, filename, kind string, data []byte) {
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(200, kind, data)
}
func skillInputError(c *gin.Context, err error, msg string) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		c.JSON(413, gin.H{"code": "skill_limit", "error": "请求体超限"})
		return
	}
	c.JSON(400, gin.H{"code": "invalid_skill", "error": msg})
}
func skillUpload(c *gin.Context, max int64) (string, []byte, bool) {
	const msg = "请使用 multipart/form-data 上传一个 file 文件"
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, max+65536)
	m, err := c.Request.MultipartReader()
	if err != nil {
		skillInputError(c, err, msg)
		return "", nil, false
	}
	f, err := m.NextPart()
	if err != nil || f.FormName() != "file" || f.FileName() == "" {
		skillInputError(c, err, msg)
		return "", nil, false
	}
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if int64(len(b)) > max {
		err = &http.MaxBytesError{Limit: max}
	}
	if err != nil {
		skillInputError(c, err, msg)
		return "", nil, false
	}
	if _, err = m.NextPart(); err != io.EOF {
		skillInputError(c, err, msg)
		return "", nil, false
	}
	return f.FileName(), b, true
}
