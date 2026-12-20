import { isLosslessNumber, parse, stringify } from 'lossless-json'
import { api, ApiError, request } from '@/lib/api'
import type { Run } from '@/runs/model'

export type NamedOption = { name: string; description: string }
export type Options = { models: { id: string }[]; environment: NamedOption[]; scheduler: { cronEnabled: boolean; timezone: string } }
export const instructions = {
  goal: ['采集目标', '例如：采集在售笔记本电脑的商品信息'],
  scope: ['采集范围', '仅采集笔记本电脑分类，排除配件和二手商品'],
  strategy: ['采集策略', '遍历列表分页，进入商品详情页读取规格参数'],
  completionCriteria: ['完成条件', '处理完全部分页或达到记录上限时结束'],
} as const
export const limits = {
  timeoutSeconds: ['执行时间（秒）', 300, 86400], maxRecords: ['采集记录数', 100, 100000],
  maxTurns: ['模型调用轮数', 30, Number.MAX_SAFE_INTEGER], maxTokens: ['Token 数量', 250000, Number.MAX_SAFE_INTEGER],
  maxFiles: ['文件数量', 50, Number.MAX_SAFE_INTEGER], maxFileSizeMB: ['单个文件大小（MB）', 5, 100],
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
  return new Map(names.filter(name => !available.has(name)).map(name => [name, '环境变量已不存在，请移除或重新配置']))
}

export function emptyTask(): Input {
  return { name: '', datasetId: '', priority: 0, enabled: true, cron: null, definition: {
    instruction: { goal: '', scope: '', strategy: '', completionCriteria: '', entryURLs: [''], allowedHosts: [] },
    parameters: {}, acquisition: {}, capabilities: { browser: { enabled: true, snapshotMode: 'none' }, skills: [], environment: [] },
    model: { id: '', thinkingLevel: 'off' }, limits: {},
  } }
}
export async function getTask(id: string, signal: AbortSignal) {
  if (!/^[a-f\d-]{36}$/i.test(id)) throw new ApiError('任务 ID 无效', 400)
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
  if (!value || typeof value !== 'object' || isLosslessNumber(value) || Array.isArray(value)) throw Error('需要 JSON 对象')
  return value as Record<string, unknown>
}
export const pretty = (value: unknown) => stringify(value, null, 2) ?? '{}'
export const enqueue = (id: string) => api<{runId: string}>(`tasks/${id}/run`, { method: 'POST' })
export function domain(task: Task) {
  const first = task.definition.instruction.entryURLs?.[0]
  if (first) { try { return new URL(first).hostname } catch { return '' } }
  return ''
}
export function relative(value: string, now: number) {
  const minutes = Math.floor((now - Date.parse(value)) / 60000)
  if (minutes < 1) return '刚刚'
  if (minutes < 60) return `${minutes} 分钟前`
  if (minutes < 1440) return `${Math.floor(minutes / 60)} 小时前`
  return `${Math.floor(minutes / 1440)} 天前`
}
export function nextTime(value: string | null, zone?: string) {
  if (!value) return '—'
  const opts = { timeZone: zone, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false } as const
  try { return new Date(value).toLocaleString('zh-CN', opts).replaceAll('/', '-') }
  catch { return value }
}
