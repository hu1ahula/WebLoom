import { t } from '@/i18n'
import { platformTime } from '@/i18n/format'
export const frequencies = { interval: 'tasks.modes.interval', hour: 'tasks.modes.hour', day: 'tasks.modes.day', week: 'tasks.modes.week', month: 'tasks.modes.month', custom: 'tasks.modes.custom' }
export const weekdays = ['tasks.sun','tasks.mon','tasks.tue','tasks.wed','tasks.thu','tasks.fri','tasks.sat']
export type Schedule = { mode: keyof typeof frequencies; minutes: number; time: string; weekday: number; day: number; custom: string }
export function decode(cron: string | null) {
  const plan: Schedule = { mode: 'day', minutes: 15, time: '09:00', weekday: 1, day: 1, custom: cron ?? '0 9 * * *' }
  if (!cron) return plan
  const parts = cron.trim().split(/\s+/)
  const [m = '', h = '', d = '', month, w = ''] = parts
  const interval = Number(m.match(/^\*\/(\d+)$/)?.[1])
  plan.mode = 'custom'
  if (parts.length !== 5 || month !== '*') return plan
  if (interval > 0 && interval < 60 && h === '*' && d === '*' && w === '*') {
    plan.mode = 'interval'; plan.minutes = interval
  } else if (/^[0-5]?\d$/.test(m) && (h === '*' || /^([01]?\d|2[0-3])$/.test(h))) {
    plan.time = `${h === '*' ? '00' : h.padStart(2,'0')}:${m.padStart(2,'0')}`
    if (d === '*' && w === '*') plan.mode = h === '*' ? 'hour' : 'day'
    else if (h !== '*' && d === '*' && /^[0-6]$/.test(w)) { plan.mode = 'week'; plan.weekday = +w }
    else if (h !== '*' && w === '*' && /^([1-9]|[12]\d|3[01])$/.test(d)) { plan.mode = 'month'; plan.day = +d }
  }
  return plan
}
export function encode(p: Schedule) {
  if (p.mode === 'custom') return p.custom.trim()
  if (p.mode === 'interval') return `*/${p.minutes} * * * *`
  if (!p.time) return ''
  const [hour, minute] = p.time.split(':').map(Number)
  return `${minute} ${p.mode === 'hour' ? '*' : hour} ${p.mode === 'month' ? p.day : '*'} * ${p.mode === 'week' ? p.weekday : '*'}`
}
export function scheduleLabel(cron: string | null, enabled: boolean) {
  if (cron === null) return t('tasks.manual')
  if (!enabled) return t('tasks.paused')
  const p = decode(cron)
  const time = platformTime(`2000-01-01T${p.time}:00`, 'hour')
  switch (p.mode) {
    case 'interval': return t('tasks.every', { count: p.minutes })
    case 'hour': return t('tasks.hourly', { minute: p.time.slice(-2) })
    case 'day': return t('tasks.daily', { time })
    case 'week': return t('tasks.weekly', { day: t(weekdays[p.weekday]!), time })
    case 'month': return t('tasks.monthly', { day: p.day, time })
    default: return cron
  }
}
