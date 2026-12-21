import { money } from '@/i18n/format'
export { count, dateTime } from '@/i18n/format'
import type { Schema } from '@/datasets/model'

export const statuses = {
  queued: 'runs.queued', starting: 'runs.starting', running: 'runs.running', cancelling: 'runs.cancelling',
  completed: 'runs.completed', failed: 'runs.failed', cancelled: 'runs.cancelled', timeout: 'runs.timeout',
} as const
export const triggers = { manual: 'runs.manual', scheduled: 'runs.scheduled', api: 'runs.api' } as const
export type Status = keyof typeof statuses
export type Action = 'cancel' | 'rerun' | 'priority'
export const actions = { cancel: 'runs.cancel', rerun: 'runs.rerun', priority: 'runs.priority' } as const

interface Cost { total: number | null; currency: string; source: string }
interface Metrics { model?: string; cost?: Cost; turns?: number; records?: number; batches?: number; files?: number }
export interface Progress extends Metrics {
  tokens: number; currentTool?: string; lastError?: string; seq: number; missing: number; durationSeconds: number
}
export interface Run {
  id: string; taskId: string; taskName?: string; status: Status; triggerType: keyof typeof triggers
  priority: number; createdAt: string; startedAt: string | null; finishedAt: string | null
  containerId: string | null; progress?: Progress
  result: Metrics & {
    reason?: string; sink?: 'kafka' | 'local'; tokens?: number
    usage?: { totalTokens: number; input: number; output: number; cacheRead: number; cacheWrite: number }
  }
}
export interface RunRow extends Run { totalCount: number }
export interface RunDetail extends Run {
  taskSnapshot: {
    capabilities?: { skills?: string[]; environment?: string[] }
    instruction: {
      name: string; goal?: string; scope?: string; strategy?: string; entryURLs?: string[]; completionCriteria?: string
    }
    output?: { datasetId?: string; jsonSchema?: Schema; fields?: { name: string; type: string; description: string }[] }
  }
}
export interface WorkerEvent {
  seq: number; at: string; type: string; turn?: number; tool?: string; ok?: boolean
  id?: string; parentId?: string; durationMs?: number
  args?: Record<string, unknown>; argsOmitted?: 'size' | 'credentials'
  model?: string; sink?: string; tokens?: number; error?: string; reason?: string
  text?: string; stopReason?: string; receipt?: { count?: number; total?: number }; status?: string
}

export const active = (status: Status) => ['queued', 'starting', 'running', 'cancelling'].includes(status)
export const shortId = (id: string) => `${id.slice(0, 8)}…${id.slice(-6)}`
export const records = (r: Run) => r.result.records ?? r.progress?.records
export const tokens = (r: Run) => r.result.usage?.totalTokens ?? r.result.tokens ?? r.progress?.tokens
export function cost(r: Run) {
  const v = r.result.cost ?? r.progress?.cost
  if (v?.total == null) return '—'
  return money(v.total, v.currency)
}
const pad = (n: number) => String(n).padStart(2, '0')
export function duration(r: Run, now: number) {
  if (!r.startedAt) return '—'
  const seconds = Math.max(0, Math.floor(((r.finishedAt ? Date.parse(r.finishedAt) : now) - Date.parse(r.startedAt)) / 1000))
  const h = Math.floor(seconds / 3600)
  return `${h ? pad(h) + ':' : ''}${pad(Math.floor(seconds / 60) % 60)}:${pad(seconds % 60)}`
}

// Keep dashboard instants (including offsets and microseconds) intact on drill-down.
export function linkedRange(query: { from?: unknown; to?: unknown }) {
  const { from, to } = query
  if (typeof from !== 'string' || typeof to !== 'string') return
  const timestamp = /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)$/
  if (timestamp.test(from) && timestamp.test(to) && Date.parse(from) < Date.parse(to)) return {from,to}
}

// Build local-calendar boundaries, including the end date, even across DST changes.
export function rangeParams(range: string, start: string, end: string) {
  if (!range) return {}
  const custom = range === 'custom'
  const from = custom ? new Date(`${start}T00:00:00`) : new Date()
  const to = custom ? new Date(`${end}T00:00:00`) : new Date(from)
  from.setHours(0, 0, 0, 0)
  to.setHours(0, 0, 0, 0)
  if (!custom) from.setDate(from.getDate() - Number(range) + 1)
  to.setDate(to.getDate() + 1)
  if (!(from < to)) return null
  return { from: from.toISOString(), to: to.toISOString() }
}
