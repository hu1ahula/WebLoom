import { spawn } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import type { Usage } from '@earendil-works/pi-ai'
import type { JsonAgentSessionEvent, RpcExtensionUIRequest, RpcResponse } from '@earendil-works/pi-coding-agent'
import type { Task } from './task.ts'
import { runtime } from './context.ts'

type Log = (type: string, data?: object) => void

// Keep the event well below the platform's 64 KiB line limit. Never duplicate
// submitted batches or attachment bodies in the tool argument journal.
export function toolArguments(tool: string, input: unknown) {
  if (!input || typeof input !== 'object' || Array.isArray(input)) return {}
  const args = input as Record<string, unknown>
  const summary = tool === 'submit_records' ? {
    sourceURL: args.sourceURL, recordCount: Array.isArray(args.records) ? args.records.length : undefined,
  } : tool === 'upload_file' ? {
    format: args.format, size: typeof args.text === 'string' ? Buffer.byteLength(args.text) : undefined,
  } : args
  try {
    const payload = JSON.stringify(summary)
    if (Buffer.byteLength(payload) > 16384) return { argsOmitted: 'size' }
    // A credential may appear in a nested form, URL or an inline Code Mode script.
    if (/user[_. -]?name|pass[_. -]?word|\b(?:user|login|pass|pwd|passwd)\b["']?\s*[:=]|用户名|密码|:\/\/[^/\s"']+@/i.test(payload))
      return { argsOmitted: 'credentials' }
    return { args: summary }
  } catch {
    return { argsOmitted: 'size' }
  }
}

export function emptyUsage() {
  return { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, totalTokens: 0 }
}

// Pi's cost.total already prefers the provider's billed amount over its catalog estimate.
export function createCostTracker(hasCatalogCost: boolean) {
  let total = 0, estimated = false, reported = false, missing = false
  return {
    add(turn: Usage) {
      const cost = turn?.cost
      if (!cost || !Number.isFinite(cost.total) || cost.total < 0) {
        missing = true
        return
      }
      if (cost.totalFromProvider) reported = true
      else if (hasCatalogCost && turn.totalTokens > 0) estimated = true
      else missing = true
      total += cost.total
    },
    summary() {
      if (missing || (!estimated && !reported)) return { currency: 'USD', total: null, source: 'unavailable' }
      const source = estimated && reported ? 'mixed' : reported ? 'provider' : 'catalog'
      return { currency: 'USD', total: Number(total.toFixed(12)), source }
    }
  }
}

// RPC records are delimited by LF only (U+2028 and U+2029 can occur in JSON).
function readLines(stream: NodeJS.ReadableStream, consume: (line: string) => void) {
  let pending = ''
  stream.setEncoding('utf8')
  stream.on('data', chunk => {
    const lines = (pending + chunk).split('\n')
    pending = lines.pop()!
    for (const line of lines) if (line.trim()) consume(line)
  })
}

export async function supervise(task: Task, dir: string, log: Log, signal: AbortSignal) {
  const { args, cwd, browser, prompt, model, hasCatalogCost } = runtime(task, dir)
  const costs = createCostTracker(hasCatalogCost)
  const { maxTurns, maxTokens } = task.limits
  const entry = fileURLToPath(import.meta.resolve('@earendil-works/pi-coding-agent/rpc-entry'))
  const env = { ...process.env, CRAWL_ATTEMPT_DIR: dir, PI_OFFLINE: '1' }
  const child = spawn(process.execPath, [entry, ...args], { cwd, env, windowsHide: true })
  log('pi.start', { pid: child.pid, browser, model,
    snapshotMode: task.capabilities.browser.enabled ? task.capabilities.browser.snapshotMode : undefined })
  const usage = emptyUsage()
  let turns = 0, settled = false
  let records = 0, batches = 0, submitError = ''
  let failure = '', diagnostics = '', modelError = ''
  let killTimer: NodeJS.Timeout | undefined

  // EOF lets Pi close its MCP child and browser before the process exits.
  function finish(reason = '') {
    if (reason) failure ||= reason
    if (killTimer) return
    if (!child.stdin.destroyed) {
      if (!settled) child.stdin.write('{"type":"abort","id":"stop"}\n')
      child.stdin.end()
    }
    killTimer = setTimeout(() => child.kill('SIGKILL'), 5000)
  }
  const stop = () => finish(String(signal.reason))
  signal.addEventListener('abort', stop, { once: true })
  child.stdin.on('error', () => { if (!settled) finish('Pi RPC 输入流关闭') })
  readLines(child.stderr, line => {
    diagnostics = (diagnostics + '\n' + line).slice(-1600)
  })
  let startupError = ''
  function onEvent(e: JsonAgentSessionEvent | RpcResponse | RpcExtensionUIRequest) {
    switch (e.type) {
      case 'extension_ui_request':
        if (e.method === 'notify' && e.notifyType === 'error' && !turns) startupError = e.message
        break
      case 'response':
        if (!e.success) finish(e.error)
        else if (e.command === 'prompt' && e.data.disposition === 'handled') finish(startupError || 'Pi 未启动任务')
        break
      case 'turn_start':
        turns++
        if (maxTurns > 0 && turns > maxTurns) finish('超过 maxTurns')
        else log('turn.start', { turn: turns })
        break
      case 'message_end':
        if (e.message.role === 'assistant') {
          const turn = e.message.usage
          usage.input += turn?.input ?? 0
          usage.output += turn?.output ?? 0
          usage.cacheRead += turn?.cacheRead ?? 0
          usage.cacheWrite += turn?.cacheWrite ?? 0
          usage.totalTokens += turn?.totalTokens ?? 0
          // Pi can emit an empty cancellation message after the last billed turn.
          if (turn?.totalTokens || turn?.cost?.totalFromProvider || !['aborted', 'error'].includes(e.message.stopReason))
            costs.add(turn)
          const text = e.message.content.filter(c => c.type === 'text').map(c => c.text).join('')
          modelError = e.message.errorMessage ?? ''
          if (e.message.stopReason === 'error') modelError ||= '模型请求失败'
          if (e.message.stopReason === 'length') modelError = '模型输出被截断'
          log('model.response', { text: text.slice(0, 800), tokens: usage.totalTokens, cost: costs.summary(), stopReason: e.message.stopReason })
          if (maxTokens > 0 && usage.totalTokens > maxTokens) finish('超过 maxTokens')
        }
        break
      case 'tool_execution_start':
        log('tool.start', { tool: e.toolName, id: e.toolCallId, parentId: e.parentToolCallId, turn: turns,
          ...toolArguments(e.toolName, e.args) })
        break
      case 'tool_execution_end': {
        let error = e.isError ? e.result.content?.map((c: {text?: string}) => c.text).join('\n')
          .split('Tool calls made before')[0].slice(-600) : undefined
        const receipt = !e.isError && ['submit_records', 'upload_file'].includes(e.toolName)
          ? e.result.details : undefined
        if (e.toolName === 'submit_records') {
          if (receipt && Number.isInteger(receipt.count) && receipt.count > 0 && receipt.count <= 100 &&
              receipt.total === records + receipt.count && typeof receipt.submittedAt === 'string') {
            records = receipt.total
            batches++
            submitError = ''
          } else {
            error ||= '未收到有效的提交回执'
            submitError = error
          }
        }
        const skill = !e.isError && e.toolName === 'read' ? e.result.details?.skill : undefined
        log('tool.end', { tool: e.toolName, id: e.toolCallId, parentId: e.parentToolCallId, turn: turns,
          durationMs: e.durationMs, ok: !e.isError && !error, error, receipt, skill })
        break
      }
      case 'agent_settled':
        settled = true
        finish(modelError || (e.aborted ? 'Pi 已中止' : ''))
        break
    }
  }
  readLines(child.stdout, line => {
    try { onEvent(JSON.parse(line)) }
    catch (err) { finish('无法处理 Pi RPC 事件 ' + String(err)) }
  })
  const exited = new Promise<number | null>(resolve => {
    child.once('error', err => { failure ||= err.message })
    child.once('close', resolve)
  })
  if (signal.aborted) stop()
  else child.stdin.write(JSON.stringify({ type: 'prompt', id: 'run', message: prompt }) + '\n')
  const exit = await exited
  clearTimeout(killTimer)
  signal.removeEventListener('abort', stop)
  if (!settled || exit !== 0) failure ||= 'Pi 意外退出 ' + exit + diagnostics
  if (diagnostics && failure) log('pi.diagnostic', { text: diagnostics })
  return { model, turns, usage, cost: costs.summary(), records, batches, failure: failure || submitError }
}
