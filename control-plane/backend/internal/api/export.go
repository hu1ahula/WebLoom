package api

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"crawler/control-plane/internal/dataset"
	"crawler/control-plane/internal/store"
	"github.com/gin-gonic/gin"
)

// Dataset field names start with a letter, so metadata can never shadow a business value.
const submittedField = "__submittedAt"

func exportColumns(ds store.Dataset, selection string) ([]string, error) {
	schema, err := dataset.ParseSchema(ds.JsonSchema)
	if err != nil {
		return nil, err
	}
	names := schema.Order
	valid := map[string]bool{submittedField: true}
	for name := range schema.Properties {
		valid[name] = true
	}
	if selection != "" {
		names = strings.Split(selection, ",")
	}
	for _, name := range names {
		if !valid[name] {
			return nil, store.Invalid("导出字段不存在或重复")
		}
		delete(valid, name)
	}
	return names, nil
}

func csvCell(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	if raw[0] != '"' {
		return string(raw)
	}
	var text string
	_ = json.Unmarshal(raw, &text)
	// Web content is untrusted. Prevent formula execution when CSV is opened in spreadsheets.
	if strings.IndexAny(strings.TrimSpace(text), "=+-@＝＋－＠") == 0 || strings.IndexAny(text, "\t\r\n") == 0 {
		return "'" + text
	}
	return text
}

func (s server) exportRecords(c *gin.Context, ds store.Dataset, p store.ListRecordsParams) {
	format := c.Query("format")
	mime := map[string]string{"csv": "text/csv; charset=utf-8", "jsonl": "application/x-ndjson"}[format]
	scope := c.DefaultQuery("scope", "all")
	if mime == "" || (scope != "all" && scope != "page") {
		respond(c, 0, nil, store.Invalid("导出格式或范围无效"))
		return
	}
	names, err := exportColumns(ds, c.Query("fields"))
	if err != nil {
		respond(c, 0, nil, err)
		return
	}
	ctx := c.Request.Context()
	if deadline, ok := ctx.Deadline(); ok {
		err := http.NewResponseController(c.Writer).SetWriteDeadline(deadline)
		if err != nil && !errors.Is(err, http.ErrNotSupported) {
			respond(c, 0, nil, err)
			return
		}
	}
	c.Header("Content-Type", mime)
	c.Header("Content-Disposition", `attachment; filename="records-`+ds.ID.String()+`.`+format+`"`)
	c.Header("X-Content-Type-Options", "nosniff")
	out := bufio.NewWriterSize(c.Writer, 64*1024)
	table := csv.NewWriter(out)
	if format == "csv" {
		_, err = out.WriteString("\uFEFF")
		if err == nil {
			err = table.Write(names)
		}
	}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	if err == nil {
		err = s.q.StreamRecords(ctx, p, func(r store.ListRecordsRow) error {
			var data map[string]json.RawMessage
			if err := json.Unmarshal(r.Data, &data); err != nil {
				return err
			}
			data[submittedField], _ = r.SubmittedAt.MarshalJSON()
			if format == "csv" {
				cells := make([]string, len(names))
				for i, key := range names {
					cells[i] = csvCell(data[key])
				}
				return table.Write(cells)
			}
			projected := make(map[string]json.RawMessage, len(names))
			for _, key := range names {
				if value, ok := data[key]; ok {
					projected[key] = value
				}
			}
			return enc.Encode(projected)
		})
	}
	if err == nil && format == "csv" {
		table.Flush()
		err = table.Error()
	}
	if err == nil {
		err = out.Flush()
	}
	if err != nil {
		// A partial export must not look like a successfully completed download.
		if c.Writer.Written() {
			panic(http.ErrAbortHandler)
		}
		c.Writer.Header().Del("Content-Disposition")
		c.Writer.Header().Del("Content-Type")
		respond(c, 0, nil, err)
	}
}
