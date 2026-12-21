import { t } from '@/i18n'
import { stringify, isLosslessNumber } from 'lossless-json'
import { keys, type Schema } from '@/datasets/model'
import { dateTime, shortId } from '@/runs/model'

export type Field = { name: string; label?: string; type: string; description: string; schema?: Schema }
export type Dataset = { id: string; name: string; jsonSchema: Schema }
export type Choice = { id: string; name?: string; createdAt?: string; jsonSchema?: Schema }
export type Row = { data: Record<string, unknown>; submittedAt: string }
export type Column = Field & { visible: boolean; width?: number }
export const stamp: Field = { name: '__submittedAt', type: 'time', description: '' }
export const title = (f: Field) => f.name === stamp.name ? t('data.submittedAt') : f.label || f.name
export const numberField = (f: Field) => ['integer', 'number'].includes(f.type)
export const choiceName = (v: Choice) => v.name || (v.createdAt ? `${dateTime(v.createdAt)} · ${shortId(v.id)}` : shortId(v.id))
export function defaults(ds: Pick<Dataset, 'jsonSchema'>): Column[] {
  const fields = keys(ds.jsonSchema).map(name => {
    const schema = ds.jsonSchema.properties![name]!
    return { name, label: schema.title, description: schema.description ?? '', type: schema.type, schema }
  })
  return [...fields, stamp].map(f => ({ ...f, visible: true }))
}
export function columnsFor(ds: Dataset): Column[] {
  const fields = defaults(ds)
  try {
    const saved = JSON.parse(localStorage.getItem(`crawler.columns.${ds.id}`) || '[]')
    const remaining = new Map(fields.map(f => [f.name, f]))
    const result: Column[] = []
    for (const pref of saved) {
      const col = remaining.get(pref.name)
      if (!col) continue
      result.push({ ...col, visible: pref.visible !== false, width: Number.isInteger(pref.width) ? clamp(pref.width) : undefined })
      remaining.delete(pref.name)
    }
    result.push(...remaining.values())
    if (result.some(c => c.visible)) return result
  } catch { /* A damaged preference never prevents browsing. */ }
  return fields
}
export const clamp = (n: number) => Math.min(960, Math.max(94, Math.round(n)))
export const json = (value: unknown) => stringify(value, null, 2) ?? ''
export function cell(row: Row, key: string) {
  if (key === stamp.name) return dateTime(row.submittedAt)
  return Object.hasOwn(row.data, key) ? row.data[key] : undefined
}
export const nested = (v: unknown): v is Record<string, unknown> | unknown[] => v !== null && typeof v === 'object' && !isLosslessNumber(v)
export function text(v: unknown): string {
  if (v == null || v === '') return '—'
  if (typeof v === 'boolean') return v ? t('common.yes') : t('common.no')
  if (Array.isArray(v)) {
    if (!v.length) return '[]'
    if (nested(v[0])) return t('data.items', { count: v.length })
    return v.slice(0, 2).map(text).join(t('common.separator')) + (v.length > 2 ? ` … (${v.length})` : '')
  }
  if (nested(v)) return t('data.fields', { count: Object.keys(v).length })
  return String(v)
}
export function link(v: unknown) {
  if (typeof v !== 'string' || !/^https?:\/\/\S+$/i.test(v)) return
  try {
    const u = new URL(v)
    if (!u.username && !u.password) return u.href
  } catch { /* Display malformed URLs as ordinary text. */ }
}
