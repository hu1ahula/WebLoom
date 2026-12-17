export const frequencies = { interval: '每隔 N 分钟', hour: '每小时', day: '每天', week: '每周', month: '每月', custom: '自定义 Cron' }
export const weekdays = ['周日','周一','周二','周三','周四','周五','周六']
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
  if (cron === null) return '手动执行'
  if (!enabled) return '已暂停'
  const p = decode(cron)
  switch (p.mode) {
    case 'interval': return `每隔 ${p.minutes} 分钟`
    case 'hour': return `每小时 ${p.time.slice(-2)} 分`
    case 'day': return `每天 ${p.time}`
    case 'week': return `每${weekdays[p.weekday]} ${p.time}`
    case 'month': return `每月 ${p.day} 日 ${p.time}`
    default: return cron
  }
}
