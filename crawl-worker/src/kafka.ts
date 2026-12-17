import { connect } from 'node:net'
import kafka, { type Producer } from 'kafkajs'
import type { RecordSink } from './records.ts'

type BatchProducer = Pick<Producer, 'connect' | 'send' | 'disconnect'>

type KafkaConfig = { brokers: string[], topic: string, loopbackHost?: string }

// Kafka can return a loopback leader even when bootstrap used a routable name.
export function brokerHost(host: string, replacement?: string) {
  return replacement && ['localhost', '127.0.0.1', '::1', '[::1]'].includes(host.toLowerCase()) ? replacement : host
}

function createProducer({ brokers, loopbackHost }: KafkaConfig) {
  const client = new kafka.Kafka({
    clientId: 'crawl-worker', brokers, logLevel: kafka.logLevel.NOTHING, retry: { retries: 2 },
    ...(loopbackHost ? {
      socketFactory: ({ host, port, ssl, onConnect }: import('kafkajs').ISocketFactoryArgs) => {
        if (ssl) throw Error('Kafka 回环地址映射仅支持 PLAINTEXT')
        return connect({ host: brokerHost(host, loopbackHost), port }, onConnect).setKeepAlive(true, 60_000)
      }
    } : {})
  })
  return client.producer({ allowAutoTopicCreation: false, createPartitioner: kafka.Partitioners.DefaultPartitioner })
}

export function kafkaSink(config: KafkaConfig,
  producer: BatchProducer = createProducer(config)): RecordSink {
  let connected = false
  return {
    async publish(batch, signal) {
      const value = JSON.stringify(batch)
      if (Buffer.byteLength(value) > 1_000_000) throw Error('Kafka 批次超过 1,000,000 字节，请缩小批次')
      signal?.throwIfAborted()
      if (!connected) {
        try {
          await producer.connect()
          connected = true
        } catch {
          throw Error('无法连接 Kafka，请检查 Worker 的队列配置')
        }
      }
      signal?.throwIfAborted()
      // One message keeps a tool batch on a single partition. A timeout can mean an unknown outcome.
      try {
        await producer.send({ topic: config.topic, acks: -1,
          messages: [{ key: batch.metadata.runId, value }] })
      } catch {
        throw Error(`Kafka 未确认批次（提交时间 ${batch.submittedAt}，${batch.records.length} 条），实际接收状态未知`)
      }
    },
    async close() {
      await producer.disconnect()
    }
  }
}
