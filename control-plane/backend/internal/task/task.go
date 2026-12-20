package task

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"

	platform "crawler/control-plane/internal"
	"crawler/control-plane/internal/dataset"
	"crawler/control-plane/internal/store"
	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
)

type Input struct {
	Name       string     `json:"name"`
	DatasetID  uuid.UUID  `json:"datasetId"`
	Definition Definition `json:"definition"`
	Cron       *string    `json:"cron"`
	Priority   int32      `json:"priority"`
	Enabled    *bool      `json:"enabled"`
}

type Instruction struct {
	Goal               string   `json:"goal"`
	EntryURLs          []string `json:"entryURLs"`
	AllowedHosts       []string `json:"allowedHosts"`
	Scope              string   `json:"scope"`
	Strategy           string   `json:"strategy"`
	CompletionCriteria string   `json:"completionCriteria"`
}
type Browser struct {
	Enabled      bool   `json:"enabled"`
	SnapshotMode string `json:"snapshotMode"`
}
type Definition struct {
	Instruction  Instruction                `json:"instruction"`
	Parameters   map[string]json.RawMessage `json:"parameters"`
	Acquisition  map[string]string          `json:"acquisition"`
	Capabilities struct {
		Browser     Browser  `json:"browser"`
		Skills      []string `json:"skills"`
		Environment []string `json:"environment"`
	} `json:"capabilities"`
	Model struct {
		ID            string `json:"id"`
		ThinkingLevel string `json:"thinkingLevel"`
	} `json:"model"`
	Limits map[string]json.Number `json:"limits"`
}

var limitMax = map[string]int64{"timeoutSeconds": 86400, "maxRecords": 100000, "maxTurns": 1<<53 - 1, "maxTokens": 1<<53 - 1, "maxFiles": 1<<53 - 1, "maxFileSizeMB": 100}

func (d *Definition) Validate(c platform.Config, schema *dataset.Schema) error {
	i := &d.Instruction
	for _, s := range []string{i.Goal, i.Scope, i.Strategy, i.CompletionCriteria} {
		if strings.TrimSpace(s) == "" {
			return store.Invalid("goal、scope、strategy、completionCriteria 均为必填")
		}
	}
	if i.EntryURLs == nil {
		i.EntryURLs = []string{}
	}
	if i.AllowedHosts == nil {
		i.AllowedHosts = []string{}
	}
	if d.Capabilities.Skills == nil {
		d.Capabilities.Skills = []string{}
	}
	if d.Capabilities.Environment == nil {
		d.Capabilities.Environment = []string{}
	}
	if _, err := c.SelectedEnvironment(d.Capabilities.Environment); err != nil {
		return store.Invalid(err.Error())
	}
	b := &d.Capabilities.Browser
	if b.SnapshotMode == "" {
		b.SnapshotMode = "none"
	}
	if b.SnapshotMode != "none" && b.SnapshotMode != "full" {
		return store.Invalid("snapshotMode 只支持 none 或 full")
	}
	if len(i.EntryURLs) > 10 || b.Enabled && len(i.EntryURLs) == 0 {
		return store.Invalid("浏览器任务需要入口，最多允许 10 个入口")
	}
	for _, h := range i.AllowedHosts {
		if strings.TrimSpace(h) == "" {
			return store.Invalid("allowedHosts 包含空主机名")
		}
	}
	for _, entry := range i.EntryURLs {
		u, err := url.Parse(entry)
		if err != nil || u.Hostname() == "" || u.User != nil || u.Scheme != "http" && u.Scheme != "https" {
			return store.Invalid("入口必须为不含凭证的 HTTP(S) 地址")
		}
		if len(i.AllowedHosts) > 0 && !slices.Contains(i.AllowedHosts, strings.ToLower(u.Hostname())) {
			return store.Invalid("入口超出 allowedHosts")
		}
	}
	if err := schema.ValidateAcquisition(d.Acquisition); err != nil {
		return err
	}
	if _, ok := c.Model(d.Model.ID); !ok {
		return store.Invalid("模型 ID 未配置")
	}
	if d.Model.ThinkingLevel == "" {
		d.Model.ThinkingLevel = "off"
	}
	if !slices.Contains([]string{"off", "minimal", "low", "medium", "high"}, d.Model.ThinkingLevel) {
		return store.Invalid("thinkingLevel 无效")
	}
	if d.Parameters == nil {
		d.Parameters = map[string]json.RawMessage{}
	}
	if d.Limits == nil {
		d.Limits = map[string]json.Number{}
	}
	for name, value := range d.Limits {
		max, ok := limitMax[name]
		n, err := value.Int64()
		if !ok || err != nil || n < 0 || n > max {
			return store.Invalid("limits 存在未知字段或超出范围的非负整数")
		}
	}
	return nil
}

func Schema(ctx context.Context, q *store.Queries, id uuid.UUID) (store.Dataset, *dataset.Schema, error) {
	ds, err := q.GetDataset(ctx, id)
	if err != nil {
		return ds, nil, err
	}
	schema, err := dataset.ParseSchema(ds.JsonSchema)
	return ds, schema, err
}

var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

func Schedule(expr string) (cron.Schedule, error) {
	if len(expr) > 100 || len(strings.Fields(expr)) != 5 || strings.Contains(expr, "=") {
		return nil, store.Invalid("需要五段 Cron 表达式")
	}
	return cronParser.Parse(expr)
}

func Next(c platform.Config, t store.Task, now time.Time) *time.Time {
	if !c.Scheduler.CronEnabled || !t.Enabled || t.Cron == nil {
		return nil
	}
	s, err := Schedule(*t.Cron)
	if err != nil {
		return nil
	}
	loc, err := c.Scheduler.Location()
	if err != nil {
		return nil
	}
	next := s.Next(now.In(loc))
	if next.IsZero() {
		return nil
	}
	return &next
}

func Save(ctx context.Context, q *store.Queries, c platform.Config, id uuid.UUID, in Input) (store.Task, error) {
	var zero store.Task
	if !dataset.ValidName(in.Name) {
		return zero, store.Invalid("任务名称无效")
	}
	if in.Cron != nil {
		if _, err := Schedule(*in.Cron); err != nil {
			return zero, store.Invalid("需要五段 Cron 表达式")
		}
	}
	if in.DatasetID == uuid.Nil {
		return zero, store.Invalid("请指定数据集 ID")
	}
	release, err := c.Library.Acquire(ctx, in.Definition.Capabilities.Skills)
	if err != nil {
		return zero, store.Invalid(err.Error())
	}
	defer release()
	var saved store.Task
	err = q.WithDatasetLock(ctx, in.DatasetID, func(tx *store.Queries) error {
		var err error
		saved, err = saveLocked(ctx, tx, c, id, in)
		return err
	})
	return saved, err
}

func saveLocked(ctx context.Context, q *store.Queries, c platform.Config, id uuid.UUID, in Input) (store.Task, error) {
	var zero store.Task
	_, schema, err := Schema(ctx, q, in.DatasetID)
	if err != nil {
		return zero, err
	}
	if err = in.Definition.Validate(c, schema); err != nil {
		return zero, err
	}
	raw, err := json.Marshal(in.Definition)
	if err != nil {
		return zero, err
	}
	params := store.CreateTaskParams{
		ID: id, Name: in.Name, DatasetID: in.DatasetID,
		Definition: raw, Cron: in.Cron, Priority: in.Priority, Enabled: in.Enabled == nil || *in.Enabled,
	}
	if id != uuid.Nil {
		return q.UpdateTask(ctx, store.UpdateTaskParams(params))
	}
	params.ID, err = uuid.NewV7()
	if err != nil {
		return zero, err
	}
	return q.CreateTask(ctx, params)
}
