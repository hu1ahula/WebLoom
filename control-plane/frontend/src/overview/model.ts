import { t } from '@/i18n'
import { count, money } from '@/i18n/format'
export { compact, count, platformTime as stamp } from '@/i18n/format'
export const ranges = { today: 'common.today', yesterday: 'common.yesterday', '7d': 'common.week', '30d': 'common.month', custom: 'common.custom' }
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

export const usd = (v: number | null) => v == null ? '—' : v > 0 && v < 0.000001 ? `< ${money(0.000001, 'USD', 2, 6)}` :
  money(v, 'USD', 2, v < 0.01 ? 6 : v < 1 ? 4 : 2)
export const amountNote = (v: Measure) => v.missing ? t(v.known ? 'overview.partial' : 'overview.missing', { count: count(v.missing) }) : ''

export function modelBars(items: Stats['models'], total: number | null) {
  if (!total) return []
  const bars = items.flatMap(({ name, tokens }) => tokens.total ? [{ name: name || t('overview.unknownModel'), value: tokens.total }] : [])
  if (bars.length > 5) {
    const rest = bars.splice(5)
    bars.push({ name: t('overview.other'), value: rest.reduce((sum, bar) => sum + bar.value, 0) })
  }
  return bars.map(bar => ({ ...bar, percent: bar.value * 100 / total }))
}

export function runLink(status: keyof Live['counts'], live: Live) {
  const timed = status === 'completed' || status === 'failed' || status === 'timeout'
  return { path: '/runs', query: timed ? { status, from: live.today, to: live.asOf, timeField: 'finishedAt' } : { status } }
}
