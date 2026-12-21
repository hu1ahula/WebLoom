import { createParser } from 'eventsource-parser'
import { system } from './prompt.ts'
import { tools, type Args } from './tools.ts'
import type { Settings } from './settings.ts'
import type { ToolResult } from './browser.ts'

export type Call = { id: string; type: 'function'; function: { name: string; arguments: string } }
type Image = { type: 'image_url'; image_url: { url: string } }
export type Message = { role: 'assistant' | 'user' | 'tool'; content: string | Image[]; tool_calls?: Call[]; tool_call_id?: string }
export type Hooks = {
  start: () => void
  text: (delta: string) => void
  tool: (call: Call, result?: ToolResult, error?: boolean) => void
  usage: (count?: number) => void
}

export async function readReply(stream: ReadableStream<Uint8Array>, hooks: Hooks, signal: AbortSignal): Promise<Message> {
  const calls: Call[] = []
  let content = '', done = false, finish = '', usage: number | undefined
  const parser = createParser({ onEvent({ data }) {
    if (data === '[DONE]') { done = true; return }
    let payload
    try { payload = JSON.parse(data) } catch { throw Error('模型流式响应不是有效 JSON。') }
    if (payload.error) throw Error('模型服务返回错误。请检查接口配置或上下文长度。')
    if (Number.isSafeInteger(payload.usage?.total_tokens)) usage = payload.usage.total_tokens
    const choice = payload.choices?.[0]
    if (!choice) return
    if (choice.finish_reason) finish = choice.finish_reason
    const delta = choice.delta
    if (typeof delta?.content === 'string') { content += delta.content; hooks.text(delta.content) }
    for (const part of delta?.tool_calls ?? []) {
      const i = part.index
      if (!Number.isInteger(i) || i < 0 || i >= 32) throw Error('工具调用索引异常。')
      const call = calls[i] ??= { id: '', type: 'function', function: { name: '', arguments: '' } }
      call.id += part.id ?? ''
      call.function.name += part.function?.name ?? ''
      call.function.arguments += part.function?.arguments ?? ''
    }
  } })
  const reader = stream.getReader(), decoder = new TextDecoder()
  try {
    while (!done) {
      const chunk = await reader.read()
      signal.throwIfAborted()
      if (chunk.done) break
      parser.feed(decoder.decode(chunk.value, { stream: true }))
    }
  } finally { void reader.cancel().catch(() => {}) }
  if ((!done && !finish) || (finish && !['stop','tool_calls'].includes(finish))) throw Error('回复不完整，请缩短需求后重试。')
  if (calls.length) {
    const seen = new Set<string>()
    for (const call of calls) {
      if (!call?.id || !call.function.name || seen.has(call.id)) throw Error('模型返回的工具调用不完整或重复。')
      seen.add(call.id)
    }
  } else if (!content || finish === 'tool_calls') throw Error('模型未返回可用内容。')
  hooks.usage(usage)
  return { role: 'assistant', content, ...(calls.length ? { tool_calls: calls } : {}) }
}

export async function runAgent(settings: Settings, history: Message[], signal: AbortSignal, hooks: Hooks,
  execute: (tool: string, args: Args) => Promise<ToolResult>, pageState: () => string) {
  for (let round = 0; round < 24; round++) {
    signal.throwIfAborted(); hooks.start()
    const timeout = AbortSignal.timeout(90000)
    const requestSignal = AbortSignal.any([signal, timeout])
    const response = await fetch(`${settings.base}/chat/completions`, {
      method: 'POST', redirect: 'error', credentials: 'omit', cache: 'no-store', signal: requestSignal,
      headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${settings.key}` },
      body: JSON.stringify({ model: settings.model, stream: true, stream_options: { include_usage: true }, tools,
        tool_choice: 'auto', messages: [{ role: 'system', content: `${system}\n当前连接：${pageState()}` }, ...history] }),
    })
    if (!response.ok || !response.body) {
      await response.body?.cancel()
      throw Error(`模型请求失败（HTTP ${response.status}），请检查接口、密钥、模型及上下文长度。`)
    }
    const reply = await readReply(response.body, hooks, requestSignal)
    signal.throwIfAborted()
    if (!reply.tool_calls) { history.push(reply); return }
    // Only commit complete tool groups so cancellation cannot leave dangling tool_call_ids.
    const results: Message[] = [], images: Image[] = []
    for (const call of reply.tool_calls) {
      signal.throwIfAborted(); hooks.tool(call)
      let output: ToolResult, failed = false
      try {
        let args
        try { args = JSON.parse(call.function.arguments || '{}') } catch { throw Error('工具参数 JSON 无效') }
        output = await execute(call.function.name, args)
      } catch (e) {
        failed = true
        output = { text: `执行失败：${e instanceof Error ? e.message.slice(0, 400) : '工具不可用'}` }
      }
      signal.throwIfAborted(); hooks.tool(call, output, failed)
      results.push({ role: 'tool', tool_call_id: call.id, content: output.text })
      if (output.image) images.push({ type: 'image_url', image_url: { url: output.image } })
    }
    history.push(reply, ...results)
    if (images.length) history.push({ role: 'user', content: images })
  }
  throw Error('已达到本轮 24 次模型调用上限，请确认进度后再继续。')
}
