import type { WorkerEvent } from './model'
import { groupEvents } from './timeline'

export interface Call {
  id?: string
  tool: string
  args?: Record<string, unknown>
  argsOmitted?: 'size' | 'credentials'
  result?: Message
}
export interface Message {
  role?: 'user' | 'assistant' | 'toolResult'
  text?: string
  turn?: number
  stopReason?: string
  truncated?: boolean
  calls?: Call[]
  id?: string
  tool?: string
  isError?: boolean
}

// Link only by an explicit ID. A result without its call (e.g. across pages)
// remains visible in its original position.
export function conversation(items: Message[]) {
  const calls = new Map<string, Call>()
  const rows: Message[] = []
  for (const item of items) {
    if (item.role === 'toolResult' && item.id) {
      const call = calls.get(item.id)
      if (call && call.tool === item.tool) {
        call.result = item
        calls.delete(item.id)
        continue
      }
    }
    if (item.calls?.length) {
      const copies = item.calls.map(call => ({ ...call }))
      for (const call of copies) if (call.id) calls.set(call.id, call)
      rows.push({ ...item, calls: copies })
    } else rows.push(item)
  }
  return rows
}

// While the Worker owns the session file, show only what SSE actually reports.
// Calls inside Code Mode belong to the timeline, not the model's chat history.
export function liveMessages(events: WorkerEvent[]): Message[] {
  const rows: Message[] = []
  for (const { start, end, turn } of groupEvents(events)) {
    const e = end ?? start
    if (e.type === 'model.response') {
      rows.push({ role: 'assistant', turn, text: e.text, stopReason: e.stopReason })
    } else if (start.tool && !start.parentId) {
      let row = rows.at(-1)
      if (!row || row.turn !== turn) {
        row = { role: 'assistant', turn }
        rows.push(row)
      }
      const call: Call = { tool: start.tool, id: start.id, args: start.args, argsOmitted: start.argsOmitted }
      if (e.type === 'tool.end') {
        call.result = { role: 'toolResult', isError: e.ok === false, text: e.error || (e.receipt && JSON.stringify(e.receipt, null, 2)) }
      }
      row.calls ??= []
      row.calls.push(call)
    }
  }
  return rows
}
