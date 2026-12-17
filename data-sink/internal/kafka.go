package sink

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"github.com/twmb/franz-go/pkg/kversion"
)

type Broker interface {
	kmsg.Requestor
	AddConsumeTopics(...string)
	PollRecords(context.Context, int) kgo.Fetches
	AllowRebalance()
	CommitRecords(context.Context, ...*kgo.Record) error
	PauseFetchPartitions(map[string][]int32) map[string][]int32
	ResumeFetchPartitions(map[string][]int32)
	SetOffsets(map[string]map[int32]kgo.EpochOffset)
	Produce(context.Context, *kgo.Record, func(*kgo.Record, error))
	Close()
}

// NewBroker configures the group but subscribes only after the startup checks.
func NewBroker(c Config) (*kgo.Client, error) {
	k := c.Kafka
	return kgo.NewClient(
		kgo.ClientID("crawler-data-sink"), kgo.SeedBrokers(k.Brokers...),
		kgo.MinVersions(kversion.V0_11_0()), kgo.ConsumerGroup(k.GroupID),
		kgo.DisableAutoCommit(), kgo.BlockRebalanceOnPoll(),
		kgo.RebalanceTimeout(time.Minute), kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.FetchMaxWait(250*time.Millisecond), kgo.FetchMaxBytes(k.MaxFetchBytes),
		kgo.FetchMaxPartitionBytes(k.MaxFetchBytes), kgo.MaxConcurrentFetches(1),
		// A DLQ record includes the original value plus source headers.
		kgo.RequiredAcks(kgo.AllISRAcks()), kgo.ProducerBatchMaxBytes(k.MaxFetchBytes),
		kgo.MaxBufferedRecords(c.Service.MaxInFlightBatches), kgo.RecordDeliveryTimeout(10*time.Second),
	)
}

func checkTopics(ctx context.Context, broker Broker, k Kafka) error {
	topics := []string{k.Topic}
	if k.DeadLetterTopic != "" {
		topics = append(topics, k.DeadLetterTopic)
	}
	req := kmsg.NewPtrMetadataRequest()
	req.AllowAutoTopicCreation = false
	for _, topic := range topics {
		req.Topics = append(req.Topics, kmsg.MetadataRequestTopic{Topic: &topic})
	}
	resp, err := req.RequestWith(ctx, broker)
	if err != nil || resp == nil || resp.ErrorCode != 0 {
		return errors.New("Kafka 元数据请求失败，请检查 brokers、网络与协议")
	}
	for _, name := range topics {
		found := false
		for _, topic := range resp.Topics {
			if topic.Topic == nil || *topic.Topic != name {
				continue
			}
			if topic.ErrorCode != 0 || len(topic.Partitions) == 0 {
				return fmt.Errorf("Kafka Topic %s 不可用，请检查是否已创建及访问权限", name)
			}
			for _, p := range topic.Partitions {
				if p.ErrorCode != 0 || p.Leader < 0 {
					return fmt.Errorf("Kafka Topic %s 的分区 %d 暂不可用", name, p.Partition)
				}
			}
			found = true
		}
		if !found {
			return fmt.Errorf("Kafka 未返回 Topic %s 的元数据", name)
		}
	}
	return nil
}
