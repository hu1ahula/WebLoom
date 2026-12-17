import { appendFileSync, statSync, truncateSync } from 'node:fs'
import { join } from 'node:path'
import { kafkaSink } from './kafka.ts'
import type { RecordSink } from './records.ts'

export function sinkConfig(env: NodeJS.ProcessEnv = process.env) {
  const kind = env.CRAWL_RECORD_SINK ?? 'local'
  if (kind === 'local') return { kind } as const
  if (kind !== 'kafka') throw Error('CRAWL_RECORD_SINK 仅支持 local 或 kafka')
  const brokers = (env.CRAWL_KAFKA_BROKERS ?? '').split(',').map(s => s.trim())
  if (brokers.some(b => !/^[\w.-]+:\d{1,5}$/.test(b) || +b.split(':')[1] < 1 || +b.split(':')[1] > 65535))
    throw Error('CRAWL_KAFKA_BROKERS 须为逗号分隔的 host:port 列表')
  const topic = env.CRAWL_KAFKA_TOPIC?.trim()
  if (!topic || !/^[a-zA-Z0-9._-]{1,249}$/.test(topic) || topic === '.' || topic === '..')
    throw Error('请配置有效的 CRAWL_KAFKA_TOPIC')
  const loopbackHost = env.CRAWL_KAFKA_LOOPBACK_HOST
  if (loopbackHost && !/^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,252}$/.test(loopbackHost))
    throw Error('CRAWL_KAFKA_LOOPBACK_HOST 须为不含端口的主机名或 IPv4 地址')
  return { kind, brokers, topic, ...(loopbackHost ? { loopbackHost } : {}) } as const
}

export function openSink(dir: string, config = sinkConfig()): RecordSink {
  if (config.kind === 'kafka') return kafkaSink(config)
  const path = join(dir, 'records.jsonl')
  appendFileSync(path, '')
  return {
    async publish({ metadata, datasetId, submittedAt, sourceURL, records }) {
      const body = records.map(data => JSON.stringify({
        ...metadata, datasetId, submittedAt, sourceURL, data
      }) + '\n').join('')
      // One writer per attempt. Roll back partial writes on a local I/O error.
      const offset = statSync(path).size
      try {
        appendFileSync(path, body, { flush: true })
      } catch (err) {
        truncateSync(path, offset)
        throw err
      }
    }
  }
}
