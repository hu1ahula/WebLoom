package sink

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"crawler/data-sink/internal/store"
	"github.com/twmb/franz-go/pkg/kgo"
)

// handle returns true only after a database commit or a confirmed DLQ write.
func handle(window context.Context, db store.DBTX, b Broker, dlq string, r *kgo.Record) bool {
	ctx, cancel := context.WithTimeout(window, 10*time.Second)
	defer cancel()
	start := time.Now()
	log := slog.With("topic", r.Topic, "partition", r.Partition, "offset", r.Offset)
	rows, err := DecodeMessage(r.Value)
	kind := "invalid_message"
	if err == nil {
		log = log.With("runId", rows[0].RunID.String())
		var n int64
		n, err = Append(ctx, db, rows)
		switch {
		case err == nil:
			log.Info("采集记录已写入", "rows", n, "elapsed", time.Since(start))
			return true
		case errors.Is(err, errData):
			kind = "invalid_data"
		case errors.Is(err, errReference):
			kind = "missing_run"
		default:
			log.Warn("数据库写入失败", "reason", err, "elapsed", time.Since(start))
			return false
		}
	}
	log = log.With("category", kind, "reason", err)
	if dlq == "" {
		log.Error("未配置死信 Topic，保留原消息位点")
		return false
	}

	// Keep the original bytes, including malformed JSON. Source coordinates
	// form a stable DLQ key even if a replay sends the same message again.
	dead := &kgo.Record{
		Topic: dlq,
		Key:   []byte(fmt.Sprintf("%s:%d:%d", r.Topic, r.Partition, r.Offset)),
		Value: r.Value,
		Headers: []kgo.RecordHeader{
			{Key: "source-topic", Value: []byte(r.Topic)},
			{Key: "source-partition", Value: []byte(strconv.Itoa(int(r.Partition)))},
			{Key: "source-offset", Value: []byte(strconv.FormatInt(r.Offset, 10))},
			{Key: "source-key", Value: r.Key},
			{Key: "error-category", Value: []byte(kind)},
			{Key: "error-reason", Value: []byte(err.Error())},
		},
	}
	var bad *RecordError
	if errors.As(err, &bad) {
		dead.Headers = append(dead.Headers, kgo.RecordHeader{Key: "record-number", Value: []byte(strconv.Itoa(bad.Number))})
	}
	ack := make(chan error, 1)
	b.Produce(ctx, dead, func(_ *kgo.Record, err error) { ack <- err })
	select {
	case err := <-ack:
		if err == nil {
			log.Warn("异常消息已隔离", "dlq", dlq, "elapsed", time.Since(start))
			return true
		}
	case <-ctx.Done():
	}
	log.Error("死信写入未确认，保留原消息位点", "dlq", dlq)
	return false
}
