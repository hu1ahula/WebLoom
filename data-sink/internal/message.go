package sink

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	maxMessageBytes = 1_000_000
	maxBatchRecords = 100
)

// Record maps one Worker business object to one dataset_records row.
type Record struct {
	RunID       uuid.UUID
	Data        json.RawMessage
	SubmittedAt time.Time
}

// RecordError identifies the offending object without retaining its contents.
type RecordError struct{ Number int }

func (e *RecordError) Error() string {
	return fmt.Sprintf("records 第 %d 条必须为 JSON 对象", e.Number)
}

// DecodeMessage parses one Kafka value. It returns all rows in submission order
// or no rows on error. Errors never include the payload or raw decoder errors.
func DecodeMessage(value []byte) ([]Record, error) {
	if len(value) == 0 || len(value) > maxMessageBytes {
		return nil, errors.New("Kafka 消息长度须为 1–1,000,000 字节")
	}
	if !utf8.Valid(value) {
		return nil, errors.New("Kafka 消息不是有效的 UTF-8")
	}

	// Only decode the version and fields used by the three-column table.
	var batch struct {
		Version  int `json:"version"`
		Metadata struct {
			RunID string `json:"runId"`
		} `json:"metadata"`
		SubmittedAt string          `json:"submittedAt"`
		Records     json.RawMessage `json:"records"`
	}
	if err := json.Unmarshal(value, &batch); err != nil {
		return nil, errors.New("Kafka 消息 JSON 或字段格式错误")
	}
	if batch.Version != 2 {
		return nil, errors.New("仅支持 Worker 消息 version 2")
	}
	runID, err := uuid.Parse(batch.Metadata.RunID)
	if err != nil || len(batch.Metadata.RunID) != 36 || runID == uuid.Nil {
		return nil, errors.New("metadata.runId 必须为有效的非零 UUID")
	}
	at, err := time.Parse(time.RFC3339Nano, batch.SubmittedAt)
	if err != nil || at.IsZero() {
		return nil, errors.New("submittedAt 必须为带时区的 RFC3339 时间")
	}
	at = at.UTC()

	// The envelope decoder already checked JSON syntax. Bound allocations even
	// when a malformed producer puts thousands of tiny elements in the array.
	d := json.NewDecoder(bytes.NewReader(batch.Records))
	if token, err := d.Token(); err != nil || token != json.Delim('[') || !d.More() {
		return nil, errors.New("records 必须为非空数组")
	}
	var rows []Record
	for d.More() {
		if len(rows) == maxBatchRecords {
			return nil, fmt.Errorf("records 不能超过 %d 条", maxBatchRecords)
		}
		var data json.RawMessage
		if err := d.Decode(&data); err != nil || len(data) == 0 || data[0] != '{' {
			return nil, &RecordError{Number: len(rows) + 1}
		}
		rows = append(rows, Record{RunID: runID, Data: data, SubmittedAt: at})
	}
	return rows, nil
}
