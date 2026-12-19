export const ranges = { today: '今天', yesterday: '昨天', '7d': '近 7 天', '30d': '近 30 天', custom: '自定义' }
export type Range = keyof typeof ranges
export interface Measure { total: number | null; known: number; missing: number }
export interface Live {
  asOf: string; today: string; timezone: string; cronEnabled: boolean
  counts: Record<'running' | 'queued' | 'starting' | 'cancelling' | 'completed' | 'failed' | 'timeout', number>
  upcoming: { id: string; name: string; nextRunAt: string }[]
}
export interface Stats {
  asOf: string; timezone: string; grain: 'hour' | 'day'
  from: string; to: string
  current: {
    records: number; completed: number; failed: number; timeout: number
    tokens: Measure; cost: Measure
  }
  series: { at: string; records: number; tokens: Measure }[]
  models: { name: string; tokens: Measure }[]
}

export const count = (v: number | null) => v == null ? '—' : v.toLocaleString('en-US')
export const compact = (v: number | null) => v == null || v < 10000 ? count(v) :
  v.toLocaleString('en-US', { notation: 'compact', maximumFractionDigits: 2 })
export const usd = (v: number | null) => v == null ? '—' : v > 0 && v < 0.000001 ? '< $0.000001' :
  '$' + v.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: v < 0.01 ? 6 : v < 1 ? 4 : 2 })
export const amountNote = (v: Measure) => v.missing ? `${v.known ? '部分统计 · ' : ''}${count(v.missing)} 次未知` : ''
export const stamp = (value: string) => value.slice(0, 16).replace('T', ' ')

export function modelBars(items: Stats['models'], total: number | null) {
  if (!total) return []
  const bars = items.flatMap(({ name, tokens }) => tokens.total ? [{ name: name || '未知模型', value: tokens.total }] : [])
  if (bars.length > 5) {
    const rest = bars.splice(5)
    bars.push({ name: '其他', value: rest.reduce((sum, bar) => sum + bar.value, 0) })
  }
  return bars.map(bar => ({ ...bar, percent: bar.value * 100 / total }))
}

export function runLink(status: keyof Live['counts'], live: Live) {
  const timed = status === 'completed' || status === 'failed' || status === 'timeout'
  return { path: '/runs', query: timed ? { status, from: live.today, to: live.asOf, timeField: 'finishedAt' } : { status } }
}
