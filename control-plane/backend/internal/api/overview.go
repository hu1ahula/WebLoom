package api

import (
	"cmp"
	"net/http"
	"slices"
	"time"

	"crawler/control-plane/internal/store"
	"crawler/control-plane/internal/task"
	"github.com/gin-gonic/gin"
)

func (s server) overview(g *gin.RouterGroup) {
	g.GET("/overview/live", s.overviewLive)
	g.GET("/overview/stats", s.overviewStats)
}

func (s server) overviewTime(c *gin.Context) (time.Time, bool) {
	c.Header("Cache-Control", "no-store")
	loc, err := s.config.Scheduler.Location()
	if err != nil {
		respond(c, 0, nil, err)
		return time.Time{}, false
	}
	return time.Now().In(loc).Truncate(time.Microsecond), true
}

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

type upcomingTask struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	NextRunAt time.Time `json:"nextRunAt"`
}

func (s server) overviewLive(c *gin.Context) {
	now, ok := s.overviewTime(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	today := midnight(now)
	counts, err := s.q.OverviewLive(ctx, store.OverviewLiveParams{Today: today, AsOf: now})
	if err != nil {
		respond(c, 0, nil, err)
		return
	}
	upcoming := []upcomingTask{}
	if s.config.Scheduler.CronEnabled {
		jobs, err := s.q.OverviewSchedules(ctx)
		if err != nil {
			respond(c, 0, nil, err)
			return
		}
		for _, job := range jobs {
			if ctx.Err() != nil {
				respond(c, 0, nil, ctx.Err())
				return
			}
			next := task.Next(s.config, store.Task{Enabled: true, Cron: job.Cron}, now)
			if next == nil {
				continue
			}
			item := upcomingTask{job.ID.String(), job.Name, *next}
			pos, _ := slices.BinarySearchFunc(upcoming, item, func(a, b upcomingTask) int {
				return cmp.Or(a.NextRunAt.Compare(b.NextRunAt), cmp.Compare(a.ID, b.ID))
			})
			if pos < 5 {
				upcoming = slices.Insert(upcoming, pos, item)
				upcoming = upcoming[:min(5, len(upcoming))]
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"asOf": now, "timezone": now.Location().String(), "today": today,
		"counts": counts, "cronEnabled": s.config.Scheduler.CronEnabled, "upcoming": upcoming})
}

// Split by local calendar days, not 24-hour durations. For a single day, walk
// real hours so a repeated hour has two distinct timestamps and offsets.
func overviewWindow(now time.Time, preset, start, end string) (store.OverviewStatsParams, string, error) {
	var p store.OverviewStatsParams
	today := midnight(now)
	days, last := 1, today
	switch preset {
	case "today":
	case "yesterday":
		last = today.AddDate(0, 0, -1)
	case "7d":
		days = 7
	case "30d":
		days = 30
	case "custom":
		first, e1 := time.Parse(time.DateOnly, start)
		final, e2 := time.Parse(time.DateOnly, end)
		if e1 != nil || e2 != nil || first.Year() < 2 || final.Before(first) || final.Sub(first) >= 90*24*time.Hour || end > today.Format(time.DateOnly) {
			return p, "", store.Invalid("请选择不超过 90 天且不含未来日期的有效范围")
		}
		days = int(final.Sub(first)/(24*time.Hour)) + 1
		last = time.Date(final.Year(), final.Month(), final.Day(), 0, 0, 0, 0, now.Location())
	default:
		return p, "", store.Invalid("无效的概览时间范围")
	}
	if preset != "custom" && (start != "" || end != "") {
		return p, "", store.Invalid("仅自定义范围可指定日期")
	}
	p.StartAt = last.AddDate(0, 0, 1-days)
	p.EndAt = last.AddDate(0, 0, 1)
	if p.EndAt.After(now) {
		p.EndAt = now
	}
	grain := "day"
	if days == 1 {
		grain = "hour"
	}
	for at := p.StartAt; at.Before(p.EndAt); {
		p.Bounds = append(p.Bounds, at)
		if days == 1 {
			at = at.Add(time.Hour)
		} else {
			at = at.AddDate(0, 0, 1)
		}
	}
	return p, grain, nil
}

func (s server) overviewStats(c *gin.Context) {
	now, ok := s.overviewTime(c)
	if !ok {
		return
	}
	p, grain, err := overviewWindow(now, c.DefaultQuery("range", "7d"), c.Query("start"), c.Query("end"))
	if err != nil {
		respond(c, 0, nil, err)
		return
	}
	rows, err := s.q.OverviewStats(c.Request.Context(), p)
	if err != nil {
		respond(c, 0, nil, err)
		return
	}
	data := overviewTotals(rows, p.Bounds)
	data["asOf"], data["timezone"], data["grain"] = now, now.Location().String(), grain
	data["from"], data["to"] = p.StartAt, p.EndAt
	c.JSON(http.StatusOK, data)
}

type measure struct {
	Total   *float64 `json:"total"`
	Known   int64    `json:"known"`
	Missing int64    `json:"missing"`
}

func (m *measure) add(value float64, known, count int64) {
	m.Known += known
	m.Missing += count - known
	if m.Known == 0 && m.Missing > 0 {
		m.Total = nil
		return
	}
	if m.Total == nil {
		m.Total = new(float64)
	}
	*m.Total += value
}

type overviewSummary struct {
	Records   int64   `json:"records"`
	Completed int64   `json:"completed"`
	Failed    int64   `json:"failed"`
	Timeout   int64   `json:"timeout"`
	Tokens    measure `json:"tokens"`
	Cost      measure `json:"cost"`
}

type overviewPoint struct {
	At      time.Time `json:"at"`
	Records int64     `json:"records"`
	Tokens  measure   `json:"tokens"`
}

type modelUsage struct {
	Name   string  `json:"name"`
	Tokens measure `json:"tokens"`
}

func overviewTotals(rows []store.OverviewStatsRow, bounds []time.Time) gin.H {
	zero := func() measure { return measure{Total: new(float64)} }
	current := overviewSummary{Tokens: zero(), Cost: zero()}
	series := make([]overviewPoint, len(bounds))
	for i, at := range bounds {
		series[i] = overviewPoint{At: at, Tokens: zero()}
	}
	byModel := map[string]*modelUsage{}
	for _, row := range rows {
		point := &series[row.Bucket-1]
		if row.Runs == 0 {
			current.Records += row.Records
			point.Records += row.Records
			continue
		}
		current.Completed += row.Completed
		current.Failed += row.Failed
		current.Timeout += row.Timeout
		current.Cost.add(row.Cost, row.CostKnown, row.Runs)
		current.Tokens.add(float64(row.Tokens), row.TokenKnown, row.Runs)
		point.Tokens.add(float64(row.Tokens), row.TokenKnown, row.Runs)
		if byModel[row.Model] == nil {
			byModel[row.Model] = &modelUsage{Name: row.Model}
		}
		byModel[row.Model].Tokens.add(float64(row.Tokens), row.TokenKnown, row.Runs)
	}
	models := make([]*modelUsage, 0, len(byModel))
	for _, m := range byModel {
		models = append(models, m)
	}
	slices.SortFunc(models, func(a, b *modelUsage) int {
		value := func(m *modelUsage) float64 {
			if m.Tokens.Total == nil {
				return -1
			}
			return *m.Tokens.Total
		}
		return cmp.Or(cmp.Compare(value(b), value(a)), cmp.Compare(a.Name, b.Name))
	})
	return gin.H{"current": current, "series": series, "models": models}
}
