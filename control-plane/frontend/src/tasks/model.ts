import { locale, t } from '@/i18n'
export { relative } from '@/i18n/format'
import { isLosslessNumber, parse, stringify } from 'lossless-json'
import { api, ApiError, request } from '@/lib/api'
import type { Run } from '@/runs/model'

export type NamedOption = { name: string; description: string }
export type Options = { models: { id: string }[]; environment: NamedOption[]; scheduler: { cronEnabled: boolean; timezone: string } }
export const instructions = {
  goal: ['tasks.goal', 'tasks.goalHint'],
  scope: ['tasks.scope', 'tasks.scopeHint'],
  strategy: ['tasks.strategy', 'tasks.strategyHint'],
  completionCriteria: ['tasks.completion', 'tasks.completionHint'],
} as const
export const limits = {
  timeoutSeconds: ['tasks.limit.time', 300, 86400], maxRecords: ['tasks.limit.records', 100, 100000],
  maxTurns: ['tasks.limit.turns', 30, Number.MAX_SAFE_INTEGER], maxTokens: ['tasks.limit.tokens', 250000, Number.MAX_SAFE_INTEGER],
  maxFiles: ['tasks.limit.files', 50, Number.MAX_SAFE_INTEGER], maxFileSizeMB: ['tasks.limit.fileSize', 5, 100],
} as const
export const limitKeys = Object.keys(limits) as (keyof typeof limits)[]
export type Rules = Record<string, string>
export interface Input {
  name: string; datasetId: string; priority: number; enabled: boolean; cron: string | null
  definition: {
    instruction: Record<keyof typeof instructions, string> & { entryURLs: string[]; allowedHosts: string[] }
    parameters: Record<string, unknown>; acquisition: Rules
    capabilities: { browser: { enabled: boolean; snapshotMode: string }; skills: string[]; environment: string[] }
    model: { id: string; thinkingLevel: string }; limits: Partial<Record<keyof typeof limits, number>>
  }
}
export interface Task extends Input { id: string; createdAt: string; updatedAt: string; nextRunAt: string | null }
export interface TaskRow extends Task {
  totalCount: number; datasetName: string; latestRun: Pick<Run, 'id' | 'status' | 'createdAt' | 'finishedAt'> | null
}
export function environmentIssues(names: string[], items: NamedOption[] = []) {
  const available = new Set(items.map(item => item.name))
  return new Map(names.filter(name => !available.has(name)).map(name => [name, t('tasks.variableGone')]))
}

export function emptyTask(): Input {
  return { name: '', datasetId: '', priority: 0, enabled: true, cron: null, definition: {
    instruction: { goal: '', scope: '', strategy: '', completionCriteria: '', entryURLs: [''], allowedHosts: [] },
    parameters: {}, acquisition: {}, capabilities: { browser: { enabled: true, snapshotMode: 'none' }, skills: [], environment: [] },
    model: { id: '', thinkingLevel: 'off' }, limits: {},
  } }
}
export async function getTask(id: string, signal: AbortSignal) {
  if (!/^[a-f\d-]{36}$/i.test(id)) throw new ApiError(() => t('tasks.invalidId'), 400)
  const response = await request(`tasks/${id}`, { signal })
  const text = await response.text()
  const task = JSON.parse(text) as Task
  task.definition.capabilities.skills ??= []
  task.definition.capabilities.environment ??= []
  // Preserve user-supplied parameter numbers when editing or copying the definition.
  task.definition.parameters = (parse(text) as Task).definition.parameters ?? {}
  return task
}
export function parameters(text: string) {
  const value = parse(text)
  if (!value || typeof value !== 'object' || isLosslessNumber(value) || Array.isArray(value)) throw Error(t('tasks.objectExpected'))
  return value as Record<string, unknown>
}
export const pretty = (value: unknown) => stringify(value, null, 2) ?? '{}'
export const enqueue = (id: string) => api<{runId: string}>(`tasks/${id}/run`, { method: 'POST' })
export function domain(task: Task) {
  const first = task.definition.instruction.entryURLs?.[0]
  if (first) { try { return new URL(first).hostname } catch { return '' } }
  return ''
}
export function nextTime(value: string | null, zone?: string) {
  if (!value) return '—'
  try { return new Date(value).toLocaleString(locale.value, { timeZone: zone, dateStyle: 'medium', timeStyle: 'short' }) }
  catch { return value }
}
