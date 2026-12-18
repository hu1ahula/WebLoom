import { dateTime, type WorkerEvent } from './model'

export const kinds = {
  system: ['系统', '#90949d'], model: ['模型', '#4a88e8'], tool: ['工具', '#9366df'],
  submit: ['提交', '#1aaa82'], file: ['文件', '#e99b36'], error: ['异常', '#e45353'],
} as const
export type Kind = keyof typeof kinds
export interface Span { start: WorkerEvent; end?: WorkerEvent; turn?: number }

// Pair by call ID, never by adjacency: Code Mode nests and overlaps calls.
// A page can start or end inside a call; keep either half independently usable.
export function groupEvents(events: WorkerEvent[]) {
  const spans: Span[] = []
  const tools = new Map<string, Span>()
  let turn: number | undefined, model: Span | undefined
  let previous: number | undefined
  for (const event of events) {
    if (previous !== undefined && event.seq !== previous + 1) turn = model = undefined
    previous = event.seq
    if (event.type === 'turn.start') turn = event.turn
    if (event.type === 'model.response' && model) {
      model.end = event
      model = undefined
      continue
    }
    if (event.type === 'tool.end' && event.id) {
      const span = tools.get(event.id)
      if (span && span.start.tool === event.tool) {
        span.end = event
        tools.delete(event.id)
        continue
      }
    }
    const span: Span = { start: event, turn: event.turn ?? (event.type === 'run.end' ? undefined : turn) }
    spans.push(span)
    if (event.type === 'turn.start') model = span
    if (event.type === 'tool.start' && event.id) tools.set(event.id, span)
  }
  return spans
}

export function kind({ start, end }: Span): Kind {
  const e = end ?? start
  if (e.type === 'pi.diagnostic' || e.error || e.ok === false || e.stopReason === 'error' ||
    e.status === 'failed' || e.status === 'timeout') return 'error'
  if (e.tool === 'submit_records') return 'submit'
  if (e.tool === 'upload_file') return 'file'
  if (e.type.startsWith('tool.')) return 'tool'
  if (e.type === 'turn.start' || e.type === 'model.response') return 'model'
  return 'system'
}
export function name({ start, end }: Span) {
  return start.tool?.replace(/^mcp__playwright__/, '') || end?.type || start.type
}
export function clock(at: string) {
  return dateTime(at).slice(11) + '.' + String(new Date(at).getMilliseconds()).padStart(3, '0')
}
export function elapsed({ start, end }: Span) {
  const ms = (end ?? start).durationMs ?? (end ? Date.parse(end.at) - Date.parse(start.at) : undefined)
  if (ms == null || ms < 0) return ''
  return ms < 1000 ? `${Math.round(ms)} ms` : `${(ms / 1000).toFixed(3)} s`
}

// Reserve a clickable minimum width and move colliding blocks to the next lane.
export function layout(spans: Span[], from: number, to: number, width: number) {
  const scale = (width - 18) / Math.max(1, to - from)
  const lanes: number[] = []
  const blocks = spans.map(span => {
    const x = (Date.parse(span.start.at) - from) * scale
    const end = span.end ? (Date.parse(span.end.at) - from) * scale : x
    const w = Math.max(16, end - x - 4)
    let lane = lanes.findIndex(right => right <= x)
    if (lane < 0) lane = lanes.length
    lanes[lane] = x + w + 6
    return { span, x, w, lane }
  })
  return { blocks, height: Math.max(66, lanes.length * 26 + 12) }
}
