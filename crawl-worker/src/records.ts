import { Ajv } from 'ajv'
import type { Task } from './task.ts'

export type Row = Record<string, unknown>
export type RecordBatch = {
  version: 2
  metadata: Task['metadata']
  datasetId: string
  submittedAt: string
  sourceURL: string
  records: Row[]
}

// Resolve only after the destination has acknowledged the entire batch.
export interface RecordSink {
  publish(batch: RecordBatch, signal?: AbortSignal): Promise<void>
  close?(): Promise<void>
}

export function createSubmitter(task: Task, sink: RecordSink) {
  const { metadata, output, instruction, limits } = task
  const { datasetId } = output
  const validate = new Ajv({ ownProperties: true }).compile(output.jsonSchema)
  let total = 0
  let pending = Promise.resolve()

  async function send(rows: Row[], sourceURL: string, signal?: AbortSignal) {
    signal?.throwIfAborted()
    const count = rows.length
    if (!count || count > 100) throw Error('每批须提交 1 到 100 条记录')
    const url = new URL(sourceURL)
    if (!['https:', 'http:'].includes(url.protocol) || url.username || url.password)
      throw Error('来源必须为无凭证的 HTTP(S) 地址')
    const hosts = instruction.allowedHosts
    if (hosts.length && !hosts.includes(url.hostname)) throw Error('来源超出 allowedHosts')
    if (limits.maxRecords > 0 && total + count > limits.maxRecords) throw Error('超过 maxRecords，请缩小批次')

    for (const [i, data] of rows.entries()) {
      if (!validate(data)) {
        const e = validate.errors![0]
        throw Error('第 ' + (i + 1) + ' 条记录校验失败 ' + e.instancePath + ' ' + e.message)
      }
    }
    const submittedAt = new Date().toISOString()
    await sink.publish({ version: 2, metadata, datasetId, submittedAt, sourceURL, records: rows }, signal)
    total += count
    return { count, total, submittedAt }
  }

  return {
    submit(rows: Row[], sourceURL: string, signal?: AbortSignal) {
      // Serialize quota checks and acknowledgements, including parallel Code Mode calls.
      const result = pending.then(() => send(rows, sourceURL, signal))
      pending = result.then(() => {}, () => {})
      return result
    },
    async close() {
      await pending
      await sink.close?.()
    }
  }
}
