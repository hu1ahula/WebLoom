import { t } from '@/i18n'
import { keys, type Schema } from '@/datasets/model'
import type { Rules } from './model'

export interface Field {
  path: string; label: string; type: string; required: boolean; description: string; parents: string[]; leaf: boolean
}
// Array elements are paths in their own right, including matrix[] and matrix[][].
export function fields(schema: Schema) {
  const list: Field[] = []
  function visit(s: Schema, path: string, parents: string[], required: boolean) {
    if (path) {
      let item = s, suffix = ''
      while (item.items) { item = item.items; suffix += '[]' }
      list.push({ path, parents, label: s.title || (path.endsWith('[]') ? t('datasets.arrayItem') : path.split('.').pop()!),
        type: item.type + suffix, required, description: s.description?.trim() ?? '', leaf: !s.properties && !s.items })
      parents = [...parents, path]
    }
    if (s.items) visit(s.items, path + '[]', parents, false)
    for (const key of keys(s)) visit(s.properties![key]!, path ? `${path}.${key}` : key, parents, !!s.required?.includes(key))
  }
  visit(schema, '', [], false)
  return list
}
export function resolve(list: Field[], overrides: Rules) {
  const rules: Rules = Object.create(null)
  const inherited = new Map<string, { value: string; custom: boolean }>()
  const rows = list.map(f => {
    const parent = inherited.get(f.parents.at(-1) ?? '')
    const fallback = parent?.custom ? parent.value : f.description || parent?.value || ''
    const own = overrides[f.path]?.trim()
    const value = own || fallback
    inherited.set(f.path, { value, custom: !!own || !!parent?.custom })
    if (value && value !== parent?.value) rules[f.path] = value
    return { ...f, value, fallback, source: !parent?.custom && f.description ? 'tasks.fieldDescription' : fallback ? 'tasks.inherited' : '' }
  })
  return { rows, rules, missing: rows.find(r => r.leaf && !r.value) }
}
// Persisted maps carry no origin flag. Rebuild defaults top down; an omitted
// child under an explicit parent must keep its previous effective instruction.
export function restore(list: Field[], saved: Rules) {
  const overrides: Rules = Object.create(null)
  const seen = new Map<string, { value: string; custom: boolean }>()
  for (const f of list) {
    const parent = seen.get(f.parents.at(-1) ?? '')
    const fallback = parent?.custom ? parent.value : f.description || parent?.value || ''
    const value = Object.hasOwn(saved, f.path) ? saved[f.path]! : parent?.value || ''
    if (value && value !== fallback) overrides[f.path] = value
    seen.set(f.path, { value, custom: !!overrides[f.path] || !!parent?.custom })
  }
  return overrides
}
