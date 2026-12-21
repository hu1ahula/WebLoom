import { computed } from 'vue'
import { locale, t } from './index'

const formats = computed(() => {
  const lang = locale.value
  const date = (options: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(lang, options)
  const number = (options: Intl.NumberFormatOptions = {}) => new Intl.NumberFormat(lang, options)
  return {
    count: number(), compact: number({ notation: 'compact', maximumFractionDigits: 2 }),
    dateTime: date({ dateStyle: 'medium', timeStyle: 'medium' }),
    short: date({ dateStyle: 'medium', timeStyle: 'short' }),
    date: date({ dateStyle: 'medium' }), time: date({ timeStyle: 'medium' }),
    clock: date({ hour: 'numeric', minute: '2-digit', second: '2-digit', fractionalSecondDigits: 3 }),
    recent: date({ month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }),
    relative: new Intl.RelativeTimeFormat(lang),
    stamp: date({ dateStyle: 'medium', timeStyle: 'short', timeZone: 'UTC' }),
    day: date({ dateStyle: 'medium', timeZone: 'UTC' }),
    axis: date({ month: 'short', day: 'numeric', timeZone: 'UTC' }),
    hour: date({ timeStyle: 'short', timeZone: 'UTC' }),
    seconds: date({ timeStyle: 'medium', timeZone: 'UTC' }),
  }
})
export const count = (n?: number | null) => n == null ? '—' : formats.value.count.format(n)
export const compact = (n: number | null) => n == null || n < 10000 ? count(n) : formats.value.compact.format(n)
export const percent = (n: number, digits: number) => n.toLocaleString(locale.value, {
  style: 'percent', minimumFractionDigits: digits, maximumFractionDigits: digits,
})
export function money(n: number, currency: string, min = 0, max = 8) {
  if (!/^[a-z]{3}$/i.test(currency)) return `${currency} ${n.toLocaleString(locale.value, { maximumFractionDigits: max })}`
  return n.toLocaleString(locale.value, { style: 'currency', currency, minimumFractionDigits: min, maximumFractionDigits: max })
}
export function dateTime(value: string | null, format: 'dateTime' | 'short' | 'date' | 'time' | 'recent' | 'clock' = 'dateTime') {
  if (!value) return '—'
  const date = new Date(value)
  return isNaN(date.getTime()) ? value : formats.value[format].format(date)
}
// Dashboard timestamps already carry the scheduler's wall time and offset, including DST transitions.
export function platformTime(value: string, format: 'stamp' | 'day' | 'axis' | 'hour' | 'seconds' = 'stamp') {
  const date = new Date(value.slice(0, 19) + 'Z')
  return isNaN(date.getTime()) ? value : formats.value[format].format(date)
}
export function relative(value: string, now: number) {
  const minutes = Math.floor((now - Date.parse(value)) / 60000)
  if (!Number.isFinite(minutes)) return '—'
  if (minutes < 1) return t('common.now')
  if (minutes < 60) return formats.value.relative.format(-minutes, 'minute')
  if (minutes < 1440) return formats.value.relative.format(-Math.floor(minutes / 60), 'hour')
  return formats.value.relative.format(-Math.floor(minutes / 1440), 'day')
}
