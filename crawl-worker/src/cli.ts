import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, realpathSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { root } from './context.ts'
import { prepareTask } from './task.ts'
import { createCostTracker, emptyUsage, supervise } from './supervisor.ts'
import { sinkConfig } from './sinks.ts'

function redact(message: string) {
  for (const key of [process.env.CRAWL_MODEL_API_KEY, process.env.CRAWL_CDP_ENDPOINT])
    if (key) message = message.replaceAll(key, '[redacted]')
  return message.replace(/([?&](?:token|api_key)=)[^&\s"]+/gi, '$1[redacted]')
}

// Only remove scratch directories of this newly created attempt.
function cleanup(dir: string) {
  const parent = realpathSync(dir)
  for (const name of ['pi', 'work']) {
    const path = join(parent, name)
    if (!existsSync(path)) continue
    try {
      if (dirname(realpathSync(path)) !== parent) throw Error('临时目录超出运行目录')
      rmSync(path, { recursive: true, maxRetries: 3 })
    } catch (err) {
      console.error('未能清理临时目录', name, redact(String(err)))
    }
  }
}

async function main(prepare: typeof prepareTask) {
  const filename = process.argv[2]
  if (!filename || process.argv.length !== 3) throw Error(`用法 node ${process.argv[1]} <task.json>`)
  const task = prepare(JSON.parse(readFileSync(filename, 'utf8').replace(/^\uFEFF/, '')))
  const sink = sinkConfig().kind
  const runs = join(root, 'runs')
  mkdirSync(runs, { recursive: true })
  const dir = mkdtempSync(join(runs, Date.now() + '-'))
  writeFileSync(join(dir, 'task.json'), JSON.stringify(task, null, 2))
  const controller = new AbortController()
  const { timeoutSeconds } = task.limits
  const timeout = timeoutSeconds > 0 ? setTimeout(() => controller.abort('timeout'), timeoutSeconds * 1000) : undefined
  const cancel = () => controller.abort('cancelled')
  process.once('SIGTERM', cancel)
  process.once('SIGINT', cancel)
  const { taskId, runId } = task.metadata
  let seq = 0
  function log(type: string, data: object = {}) {
    const event = { seq: ++seq, at: new Date().toISOString(), taskId, runId, type, ...data }
    const line = JSON.stringify(event, (_, v) => typeof v === 'string' ? redact(v) : v) + '\n'
    process.stdout.write(line)
  }
  log('run.start', { dir, sink })
  let execution
  try {
    execution = await supervise(task, dir, log, controller.signal)
  } catch (e) {
    execution = { failure: String(e), model: process.env.CRAWL_MODEL_ID || null, turns: 0,
      usage: emptyUsage(), cost: createCostTracker(false).summary(), records: 0, batches: 0 }
  } finally {
    clearTimeout(timeout)
    process.off('SIGTERM', cancel)
    process.off('SIGINT', cancel)
  }
  const { records, batches, model, turns, usage, cost } = execution
  const folder = join(dir, 'artifacts')
  const files = existsSync(folder) ? readdirSync(folder).length : 0
  if (sink === 'local' && !existsSync(join(dir, 'records.jsonl'))) writeFileSync(join(dir, 'records.jsonl'), '')
  const failure = execution.failure || (records === 0 ? '未提交有效记录' :
    !existsSync(join(dir, 'session.jsonl')) ? 'Pi 未保存会话' : '')
  const reason = redact(controller.signal.reason ?? failure)
  const status = controller.signal.reason ?? (failure ? 'failed' : 'completed')
  const result = { ...task.metadata, dir, status, reason, sink, records, batches, files, model, turns, usage, cost }
  writeFileSync(join(dir, 'result.json'), JSON.stringify(result, null, 2))
  cleanup(dir)
  log('run.end', { ...result, tokens: usage.totalTokens })
  process.exitCode = status === 'completed' ? 0 : status === 'cancelled' ? 130 : 1
}

export function runCli(prepare = prepareTask) {
  return main(prepare).catch(err => {
    console.error(redact(String(err)))
    process.exitCode = 1
  })
}

if (import.meta.main) await runCli()
