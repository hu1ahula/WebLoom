package sink

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"crawler/data-sink/internal/store"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
)

// BlockRebalanceOnPoll guards one bounded processing window. A partition
// contributes only the last record of its successful prefix to the commit.
type partitionWork struct {
	records []*kgo.Record
	done    int
}

type retry struct {
	at    time.Time
	delay time.Duration
}

func backoff(s Settings, prev time.Duration) time.Duration {
	if prev == 0 {
		return s.RetryInitial
	}
	if prev > s.RetryMax/2 {
		return s.RetryMax
	}
	return prev * 2
}

// Wake a poll even if every partition is paused. Only offsets and deadlines,
// never payloads, survive a failed poll window.
func poll(ctx context.Context, c Config, b Broker, retries map[int32]retry) kgo.Fetches {
	var next time.Time
	var resume []int32
	now := time.Now()
	for p, r := range retries {
		if r.at.IsZero() {
			continue
		}
		if !r.at.After(now) {
			resume = append(resume, p)
			retries[p] = retry{delay: r.delay}
		} else if next.IsZero() || r.at.Before(next) {
			next = r.at
		}
	}
	if len(resume) > 0 {
		b.ResumeFetchPartitions(map[string][]int32{c.Kafka.Topic: resume})
	}
	if !next.IsZero() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, next)
		defer cancel()
	}
	return b.PollRecords(ctx, c.Service.MaxInFlightBatches)
}

func consume(ctx, work context.Context, c Config, db store.DBTX, b Broker) error {
	retries := make(map[int32]retry)
	var fetchDelay time.Duration
	for ctx.Err() == nil {
		fs := poll(ctx, c, b, retries)
		if ctx.Err() != nil {
			b.AllowRebalance()
			break
		}
		failed := false
		for _, failure := range fs.Errors() {
			switch {
			case errors.Is(failure.Err, context.DeadlineExceeded):
				continue
			case errors.Is(failure.Err, kgo.ErrClientClosed):
				b.AllowRebalance()
				return errors.New("Kafka 客户端意外关闭")
			case errors.Is(failure.Err, kerr.TopicAuthorizationFailed), errors.Is(failure.Err, kerr.GroupAuthorizationFailed):
				b.AllowRebalance()
				return errors.New("Kafka Topic 或消费者组无访问权限")
			}
			failed = true
			slog.Warn("Kafka 拉取失败", "topic", c.Kafka.Topic, "partition", failure.Partition)
		}
		if fs.NumRecords() > 0 {
			processWindow(ctx, work, c, db, b, fs, retries)
			fetchDelay = 0
		}
		b.AllowRebalance()
		if failed && fs.NumRecords() == 0 {
			fetchDelay = backoff(c.Service, fetchDelay)
			select {
			case <-ctx.Done():
			case <-time.After(fetchDelay):
			}
		}
	}
	return nil
}

func processWindow(ctx, work context.Context, c Config, db store.DBTX, b Broker, fs kgo.Fetches, retries map[int32]retry) {
	groups := make(map[int32]*partitionWork)
	fs.EachRecord(func(r *kgo.Record) {
		g := groups[r.Partition]
		if g == nil {
			g = new(partitionWork)
			groups[r.Partition] = g
		}
		g.records = append(g.records, r)
	})

	// Keep processing + committing well below the 60s group rebalance timeout.
	window, cancel := context.WithTimeout(work, 20*time.Second)
	jobs := make(chan *partitionWork, len(groups))
	for _, g := range groups {
		jobs <- g
	}
	close(jobs)
	var workers sync.WaitGroup
	for range min(len(groups), c.Service.MaxConcurrentPartitions) {
		workers.Go(func() {
			for g := range jobs {
				for _, r := range g.records {
					if ctx.Err() != nil || window.Err() != nil || !handle(window, db, b, c.Kafka.DeadLetterTopic, r) {
						break
					}
					g.done++
				}
			}
		})
	}
	workers.Wait()
	cancel()

	var completed []*kgo.Record
	for _, g := range groups {
		if g.done > 0 {
			completed = append(completed, g.records[g.done-1])
		}
	}
	committed := len(completed) == 0 || commit(work, c.Service, b, completed)
	if ctx.Err() != nil || work.Err() != nil {
		return // No further polls. The next owner resumes at the broker's offsets.
	}

	// PollRecords advances local cursors even without a commit. Seek back before
	// releasing the rebalance gate so a later poll cannot skip a failed record.
	seek := make(map[int32]kgo.EpochOffset)
	var pause []int32
	for p, g := range groups {
		if !committed {
			g.done = 0 // Commit result unknown: prefer replay over loss.
		}
		if g.done > 0 {
			delete(retries, p)
		}
		if g.done == len(g.records) {
			continue
		}
		r := g.records[g.done]
		seek[p] = kgo.EpochOffset{Epoch: r.LeaderEpoch, Offset: r.Offset}
		pause = append(pause, p)
		delay := backoff(c.Service, retries[p].delay)
		retries[p] = retry{at: time.Now().Add(delay), delay: delay}
		slog.Warn("分区等待重试", "topic", r.Topic, "partition", p, "offset", r.Offset, "delay", delay)
	}
	if len(pause) != 0 {
		b.PauseFetchPartitions(map[string][]int32{c.Kafka.Topic: pause})
		b.SetOffsets(map[string]map[int32]kgo.EpochOffset{c.Kafka.Topic: seek})
	}
}

func commit(work context.Context, s Settings, b Broker, records []*kgo.Record) bool {
	ctx, cancel := context.WithTimeout(work, 10*time.Second)
	defer cancel()
	var delay time.Duration
	for ctx.Err() == nil {
		// CommitRecords adds one to each record offset, including across gaps.
		err := b.CommitRecords(ctx, records...)
		if err == nil {
			for _, r := range records {
				slog.Info("Kafka 位点已提交", "topic", r.Topic, "partition", r.Partition, "nextOffset", r.Offset+1)
			}
			return true
		}
		slog.Warn("Kafka 位点提交未确认", "partitions", len(records))
		if errors.Is(err, kerr.RebalanceInProgress) || errors.Is(err, kerr.IllegalGeneration) || errors.Is(err, kerr.UnknownMemberID) {
			return false
		}
		delay = backoff(s, delay)
		select {
		case <-ctx.Done():
		case <-time.After(delay):
		}
	}
	return false
}
