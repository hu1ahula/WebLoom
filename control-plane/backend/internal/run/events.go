package run

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	platform "crawler/control-plane/internal"
	"crawler/control-plane/internal/skill"
	"crawler/control-plane/internal/store"
	"github.com/google/uuid"
)

// Keep only the public Worker protocol. Unknown fields and raw stderr never enter the journal.
type Event struct {
	Seq          int64     `json:"seq"`
	At           time.Time `json:"at"`
	RunID        uuid.UUID `json:"runId"`
	TaskID       uuid.UUID `json:"taskId"`
	Type         string    `json:"type"`
	Model        string    `json:"model,omitempty"`
	Browser      string    `json:"browser,omitempty"`
	SnapshotMode string    `json:"snapshotMode,omitempty"`
	Sink         string    `json:"sink,omitempty"`
	Turn         int       `json:"turn,omitempty"`
	Turns        int       `json:"turns,omitempty"`
	Tokens       int64     `json:"tokens,omitempty"`
	Cost         *Cost     `json:"cost,omitempty"`
	Text         string    `json:"text,omitempty"`
	StopReason   string    `json:"stopReason,omitempty"`
	Tool         string    `json:"tool,omitempty"`
	ID           string    `json:"id,omitempty"`
	ParentID     string    `json:"parentId,omitempty"`
	DurationMS   *float64  `json:"durationMs,omitempty"`
	Args         any       `json:"args,omitempty"`
	ArgsOmitted  string    `json:"argsOmitted,omitempty"`
	OK           *bool     `json:"ok,omitempty"`
	Error        string    `json:"error,omitempty"`
	Skill        *struct {
		Name    string `json:"name"`
		File    string `json:"file"`
		Version string `json:"version,omitempty"`
	} `json:"skill,omitempty"`
	Receipt *struct {
		Count       int    `json:"count,omitempty"`
		Total       int    `json:"total,omitempty"`
		SubmittedAt string `json:"submittedAt,omitempty"`
		Ref         string `json:"ref,omitempty"`
		Size        int64  `json:"size,omitempty"`
		SHA256      string `json:"sha256,omitempty"`
	} `json:"receipt,omitempty"`
	Status  string `json:"status,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Records int    `json:"records,omitempty"`
	Batches int    `json:"batches,omitempty"`
	Files   int    `json:"files,omitempty"`
	Usage   *struct {
		TotalTokens int64 `json:"totalTokens"`
		Input       int64 `json:"input"`
		Output      int64 `json:"output"`
		CacheRead   int64 `json:"cacheRead"`
		CacheWrite  int64 `json:"cacheWrite"`
	} `json:"usage,omitempty"`
}
type Cost struct {
	Currency string   `json:"currency"`
	Total    *float64 `json:"total"`
	Source   string   `json:"source"`
}

type Progress struct {
	RunID           uuid.UUID  `json:"runId"`
	Status          string     `json:"status"`
	DurationSeconds int64      `json:"durationSeconds"`
	Model           string     `json:"model"`
	Turns           int        `json:"turns"`
	Tokens          int64      `json:"tokens"`
	Cost            *Cost      `json:"cost"`
	Records         int        `json:"records"`
	Batches         int        `json:"batches"`
	Files           int        `json:"files"`
	CurrentTool     string     `json:"currentTool,omitempty"`
	LastError       string     `json:"lastError,omitempty"`
	LastEventAt     *time.Time `json:"lastEventAt,omitempty"`
	Seq             int64      `json:"seq"`
	Missing         int64      `json:"missing"`
	Started         *time.Time `json:"-"`
}

func (p *Progress) apply(e Event) {
	p.Missing += e.Seq - p.Seq - 1
	p.Seq = e.Seq
	p.LastEventAt = &e.At
	switch e.Type {
	case "run.start":
		p.Started = &e.At
	case "pi.start":
		p.Model = e.Model
	case "turn.start":
		p.Turns = e.Turn
	case "model.response":
		p.Tokens = e.Tokens
		p.Cost = e.Cost
	case "tool.start":
		p.CurrentTool = e.Tool
	case "tool.end":
		p.CurrentTool = ""
		if e.Error != "" {
			p.LastError = e.Error
		}
		if e.OK != nil && *e.OK && e.Receipt != nil {
			v := e.Receipt
			if e.Tool == "submit_records" && v.Count > 0 && v.Count <= 100 && v.Total >= p.Records+v.Count {
				p.Records = v.Total
				p.Batches++
			}
			if e.Tool == "upload_file" && v.Ref != "" {
				p.Files++
			}
		}
	case "pi.diagnostic":
		p.LastError = e.Text
	case "run.end":
		p.summary(e)
	}
}
func (p *Progress) summary(e Event) {
	p.CurrentTool = ""
	p.Turns = e.Turns
	p.Records = e.Records
	p.Batches = e.Batches
	p.Files = e.Files
	p.Cost = e.Cost
	p.Tokens = e.Tokens
	if e.Usage != nil {
		p.Tokens = e.Usage.TotalTokens
	}
	if e.Reason != "" && p.LastError == "" {
		p.LastError = e.Reason
	}
}

const credentials = `(?i)\b(?:bearer|basic)\s+[^\s,;]+|(?:token|api[_-]?key|authorization|password|secret|cookie)["']?\s*[:=]\s*["']?(?:(?:bearer|basic)\s+)?[^\s,;&"']+|\bsk-[a-z0-9_-]{8,}`

var sensitive = regexp.MustCompile(credentials + `|(?:wss?|https?)://[^\s<>"']+[?@][^\s<>"']*`)
var sensitiveMessage = regexp.MustCompile(credentials + `|wss?://[^\s<>"']+|https?://[^/\s<>"']+@[^\s<>"']*`)
var sensitiveArg = regexp.MustCompile(credentials + `|://[^/\s"']+@|user[_. -]?name|pass[_. -]?word|\b(?:user|login|pass|pwd|passwd)\b["']?\s*[:=]|用户名|密码`)
var credentialKey = regexp.MustCompile(`(?i)^(?:user|login|pass|pwd|passwd)$|(?:token|api[_-]?key|authorization|secret|cookie)$`)

type Events struct {
	root    string
	secrets []string
	mask    *strings.Replacer
	mu      sync.RWMutex
	live    map[uuid.UUID]Progress
}

func NewEvents(c platform.Config) *Events {
	h := &Events{root: c.Docker.RunsDir, live: make(map[uuid.UUID]Progress)}
	for _, m := range c.Models {
		h.secrets = append(h.secrets, c.Credential(m.KeyEnv))
	}
	h.secrets = append(h.secrets, c.Credential(c.Browser.EndpointEnv))
	for _, variable := range c.Environment {
		h.secrets = append(h.secrets, variable.Value)
	}
	// Match the whole credential before any shorter literal it contains.
	slices.SortFunc(h.secrets, func(a, b string) int { return len(b) - len(a) })
	var pairs []string
	for _, secret := range h.secrets {
		if secret != "" {
			pairs = append(pairs, secret, "[redacted]")
		}
	}
	h.mask = strings.NewReplacer(pairs...)
	return h
}
func (h *Events) Redact(v string) string {
	return h.redact(v, sensitive)
}

// Keep ordinary web links such as catalog pagination in the user instruction.
func (h *Events) RedactMessage(v string) string {
	return h.redact(v, sensitiveMessage)
}

func (h *Events) redact(v string, pattern *regexp.Regexp) string {
	if v == "" {
		return ""
	}
	if h.mask != nil {
		v = h.mask.Replace(v)
	}
	return pattern.ReplaceAllString(v, "[redacted]")
}

// PrivateArgs tests nested arguments for credentials in both events and session messages.
func (h *Events) PrivateArgs(value any) bool {
	switch v := value.(type) {
	case string:
		if sensitiveArg.MatchString(v) {
			return true
		}
		for _, secret := range h.secrets {
			if secret != "" && strings.Contains(v, secret) {
				return true
			}
		}
	case map[string]any:
		for key, item := range v {
			if credentialKey.MatchString(key) || h.PrivateArgs(key) || h.PrivateArgs(item) {
				return true
			}
		}
	case []any:
		for _, item := range v {
			if h.PrivateArgs(item) {
				return true
			}
		}
	}
	return false
}

// Live reads only in-memory progress. List polling must never replay archived files.
func (h *Events) Live(id uuid.UUID) (Progress, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	p, ok := h.live[id]
	return p, ok
}
func (h *Events) Snapshot(r store.TaskRun) Progress {
	p, ok := h.Live(r.ID)
	var final Event
	json.Unmarshal(r.Result, &final)
	p.RunID = r.ID
	p.Status = r.Status
	p.Model = final.Model
	if !ok && r.Status != "queued" {
		_ = h.replay(r, &p, false)
	}
	if r.FinishedAt != nil {
		final.Reason = h.Redact(final.Reason)
		if final.RunID == r.ID {
			p.summary(final)
		}
		if p.LastError == "" {
			p.LastError = h.Redact(final.Reason)
		}
		p.CurrentTool = ""
	}
	start := r.StartedAt
	if start == nil {
		start = p.Started
	}
	if start != nil {
		end := time.Now()
		if r.FinishedAt != nil {
			end = *r.FinishedAt
		}
		p.DurationSeconds = max(0, int64(end.Sub(*start).Seconds()))
	}
	return p
}

// A single writer per Run. Readers only consume complete, newline-terminated entries.
type Journal struct {
	hub    *Events
	r      store.TaskRun
	file   *os.File
	skills []string
	p      Progress
}

func (h *Events) replay(r store.TaskRun, p *Progress, repair bool) error {
	name := filepath.Join(h.root, r.ID.String(), "events.jsonl")
	flag := os.O_RDONLY
	if repair {
		flag = os.O_RDWR
	}
	f, err := os.OpenFile(name, flag, 0600)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	reader := bufio.NewReaderSize(f, 1<<20)
	var offset int64
	for {
		line, err := reader.ReadSlice('\n')
		if err == io.EOF {
			if repair && len(line) > 0 {
				return f.Truncate(offset)
			}
			return nil
		}
		if err != nil {
			return err
		}
		offset += int64(len(line))
		var e Event
		if json.Unmarshal(line, &e) != nil || e.RunID != r.ID || e.TaskID != r.TaskID || e.Seq <= p.Seq {
			return errors.New("事件归档异常")
		}
		p.apply(e)
	}
}
func (h *Events) Open(r store.TaskRun) (*Journal, error) {
	dir := filepath.Join(h.root, r.ID.String())
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	names, _ := SkillNames(r)
	j := &Journal{hub: h, r: r, skills: names}
	if err := h.replay(r, &j.p, true); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "events.jsonl"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	j.file = f
	j.publish()
	return j, nil
}
func (j *Journal) publish() { j.hub.mu.Lock(); j.hub.live[j.r.ID] = j.p; j.hub.mu.Unlock() }
func (j *Journal) Close() error {
	j.hub.mu.Lock()
	delete(j.hub.live, j.r.ID)
	j.hub.mu.Unlock()
	return j.file.Close()
}
func (j *Journal) StartedAt() *time.Time { return j.p.Started }
func (j *Journal) Append(line []byte) (string, error) {
	var e Event
	if len(line) > 64<<10 || json.Unmarshal(line, &e) != nil || e.RunID != j.r.ID || e.TaskID != j.r.TaskID || e.Seq <= j.p.Seq || e.At.IsZero() {
		return "", nil
	}
	switch e.Type {
	case "run.start", "pi.start", "turn.start", "model.response", "tool.start", "tool.end", "pi.diagnostic", "run.end":
	default:
		return "", nil
	}
	if e.Type != "tool.start" {
		e.Args, e.ArgsOmitted = nil, ""
	} else if _, ok := e.Args.(map[string]any); !ok {
		e.Args = nil
		if e.ArgsOmitted != "size" && e.ArgsOmitted != "credentials" {
			e.ArgsOmitted = ""
		}
	} else if j.hub.PrivateArgs(e.Args) {
		e.Args, e.ArgsOmitted = nil, "credentials"
	} else {
		e.ArgsOmitted = ""
	}
	for _, v := range []*string{&e.Text, &e.Error, &e.Reason, &e.Browser, &e.ID, &e.ParentID, &e.Tool, &e.Model, &e.Sink, &e.SnapshotMode, &e.StopReason, &e.Status} {
		*v = j.hub.Redact(*v)
	}
	if v := e.Skill; v != nil && (e.Type != "tool.end" || e.Tool != "read" || e.OK == nil || !*e.OK || e.Error != "" ||
		!skill.ValidName(v.Name) || !slices.Contains(j.skills, v.Name) || !skill.ValidPath(v.File) ||
		(v.Version != "" && (!skill.ValidPath(v.Version) || strings.Contains(v.Version, "/"))) ||
		j.hub.Redact(v.Name) != v.Name || j.hub.Redact(v.File) != v.File || j.hub.Redact(v.Version) != v.Version) {
		e.Skill = nil
	}
	if e.Receipt != nil {
		e.Receipt.Ref = j.hub.Redact(e.Receipt.Ref)
		e.Receipt.SubmittedAt = j.hub.Redact(e.Receipt.SubmittedAt)
		e.Receipt.SHA256 = j.hub.Redact(e.Receipt.SHA256)
	}
	if e.Cost != nil {
		e.Cost.Source = j.hub.Redact(e.Cost.Source)
		e.Cost.Currency = j.hub.Redact(e.Cost.Currency)
	}
	raw, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	if len(raw) >= 1<<20 {
		return "", nil
	}
	if _, err = j.file.Write(append(raw, '\n')); err != nil {
		return "", err
	}
	j.p.apply(e)
	j.publish()
	return e.Type, nil
}

// Discard oversized lines without losing subsequent events. Docker frames can
// split a line or contain several lines, including on a remote daemon.
type Lines struct {
	pending  []byte
	skipping bool
	Consume  func([]byte) error
}

func (l *Lines) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		line, rest, done := bytes.Cut(p, []byte{'\n'})
		if len(line)+len(l.pending) > 64<<10 {
			l.skipping = true
		}
		if !l.skipping {
			l.pending = append(l.pending, line...)
		}
		if done {
			if !l.skipping {
				if err := l.Consume(l.pending); err != nil {
					return 0, err
				}
			}
			l.pending = l.pending[:0]
			l.skipping = false
		}
		p = rest
	}
	return n, nil
}
