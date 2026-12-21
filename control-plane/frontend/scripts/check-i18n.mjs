import { readFileSync, readdirSync } from 'node:fs'
import { deepStrictEqual, ok } from 'node:assert/strict'

const root = new URL('../src/i18n/locales/', import.meta.url)
const modules = ['common', 'data', 'datasets', 'login', 'navigation', 'overview', 'runs', 'skills', 'tasks']
function inspect(lang) {
  const dir = new URL(`${lang}/`, root)
  deepStrictEqual(readdirSync(dir).sort(), modules.map(name => `${name}.json`), `${lang}: unexpected resource files`)
  const keys = {}
  function visit(value, path) {
    const location = `${lang}: ${path}`
    if (typeof value === 'string') {
      ok(value.trim(), `${location} is empty`)
      keys[path] = [...new Set(Array.from(value.matchAll(/\{(\w+)\}/g), match => match[1]))].sort()
      return
    }
    ok(value && typeof value === 'object' && !Array.isArray(value) && Object.keys(value).length, `${location}: expected a nonempty object or string`)
    for (const [key, child] of Object.entries(value)) {
      ok(/^[a-z][a-zA-Z0-9]*$/.test(key), `${location}.${key}: expected camelCase`)
      visit(child, `${path}.${key}`)
    }
  }
  for (const name of modules) visit(JSON.parse(readFileSync(new URL(`${name}.json`, dir), 'utf8')), name)
  return keys
}
const zh = inspect('zh-CN')
const en = inspect('en-US')
for (const key of new Set([...Object.keys(zh), ...Object.keys(en)])) {
  deepStrictEqual(zh[key], en[key], `${key}: missing translation or mismatched parameters`)
}
console.log(`i18n: ${Object.keys(zh).length} matching translations`)
