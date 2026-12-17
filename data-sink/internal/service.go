package sink

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Run(ctx context.Context, c Config) error {
	cfg, err := c.Database.PoolConfig()
	if err != nil {
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return errors.New("无法创建 PostgreSQL 连接池")
	}
	client, err := NewBroker(c)
	if err != nil {
		pool.Close()
		return errors.New("Kafka 客户端配置无效")
	}
	return Serve(ctx, c, pool, client)
}

// Serve owns both clients. A stop signal cancels polling immediately, while
// an already started statement and its offset commit get a shared grace period.
func Serve(ctx context.Context, c Config, db Pool, broker Broker) error {
	work, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		finished <- run(ctx, work, c, db, broker)
	}()
	var err error
	timeout := c.Service.ShutdownTimeout
	select {
	case err = <-finished:
	case <-ctx.Done():
		start := time.Now()
		select {
		case err = <-finished:
		case <-time.After(timeout - timeout/5):
			cancel()
			err = errors.New("Data Sink 等待在途批次超时，未确认消息可能重放")
		}
		timeout -= time.Since(start)
	}
	cancel()
	closed := make(chan struct{})
	go func() {
		var wg sync.WaitGroup
		wg.Go(db.Close)
		wg.Go(broker.Close)
		wg.Wait()
		close(closed)
	}()
	select {
	case <-closed:
		slog.Info("Data Sink 连接已关闭")
		return err
	case <-time.After(timeout):
		return errors.Join(err, errors.New("Data Sink 关闭连接超时"))
	}
}

func run(ctx, work context.Context, c Config, db Pool, broker Broker) error {
	startup, cancel := context.WithTimeout(ctx, c.Service.StartupTimeout)
	defer cancel()
	err := checkDatabase(startup, db)
	if err == nil {
		err = checkTopics(startup, broker, c.Kafka)
	}
	if ctx.Err() != nil {
		return nil
	}
	if startup.Err() != nil {
		return errors.New("Data Sink 启动检查超时")
	}
	if err != nil {
		return err
	}
	cancel()
	broker.AddConsumeTopics(c.Kafka.Topic)
	slog.Info("Data Sink 开始消费", "event", "sink.ready", "topic", c.Kafka.Topic, "group", c.Kafka.GroupID, "dlq", c.Kafka.DeadLetterTopic != "")
	return consume(ctx, work, c, db, broker)
}
