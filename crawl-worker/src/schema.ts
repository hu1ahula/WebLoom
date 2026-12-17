import { z } from 'zod'

const fieldName = /^[a-zA-Z][a-zA-Z0-9_]{0,63}$/
const count = z.number().int().nonnegative().optional()
const bound = z.number().min(Number.MIN_SAFE_INTEGER).max(Number.MAX_SAFE_INTEGER).optional()
const common = { description: z.string().optional() }
const numeric = { minimum: bound, maximum: bound }
const en = <T extends z.ZodType>(item: T) => z.array(item).min(1).refine(a => new Set(a).size === a.length).optional()
// Children are visited explicitly so local inputs cannot bypass the depth limit.
const node = z.discriminatedUnion('type', [
  z.strictObject({ ...common, type: z.literal('object'), additionalProperties: z.literal(false),
    properties: z.record(z.string().regex(fieldName), z.unknown()), required: z.array(z.string()).optional() }),
  z.strictObject({ ...common, type: z.literal('array'), items: z.unknown(), minItems: count, maxItems: count }),
  z.strictObject({ ...common, type: z.literal('string'), minLength: count, maxLength: count, enum: en(z.string()) }),
  z.strictObject({ ...common, type: z.literal('integer'), ...numeric, enum: en(z.number().int()) }),
  z.strictObject({ ...common, type: z.literal('number'), ...numeric, enum: en(bound.unwrap()) }),
  z.strictObject({ ...common, type: z.literal('boolean'), enum: en(z.boolean()) })
])

export function checkOutput(schema: unknown, rules: Record<string,string>) {
  let fields = 0, matched = 0
  function visit(value: unknown, path: string, depth: number, covered: boolean): void {
    if (depth > 10) throw Error(`嵌套超过 10 层: ${path}`)
    const result = node.safeParse(value)
    if (!result.success) throw Error(`jsonSchema ${path || '$'} 无效: ${result.error.message}`)
    const n = result.data
    if (path && Object.hasOwn(rules, path)) {
      if (!rules[path].trim()) throw Error(`获取方式不能为空: ${path}`)
      covered = true
      matched++
    }
    if (n.type === 'object') {
      const entries = Object.entries(n.properties)
      fields += entries.length
      if (!entries.length || fields > 4096) throw Error(`字段数量无效: ${path || '$'}`)
      const required = n.required ?? []
      if (new Set(required).size !== required.length || required.some(key => !Object.hasOwn(n.properties, key)))
        throw Error(`required 无效: ${path || '$'}`)
      for (const [name, child] of entries) visit(child, path ? `${path}.${name}` : name, depth + 1, covered)
      return
    }
    if (!path) throw Error('jsonSchema 的根节点必须为 object')
    const [min, max] = n.type === 'array' ? [n.minItems, n.maxItems] : n.type === 'string' ? [n.minLength, n.maxLength]
      : n.type === 'boolean' ? [] : [n.minimum, n.maximum]
    if (min !== undefined && max !== undefined && min > max) throw Error(`范围约束无效: ${path}`)
    if (n.type === 'array') visit(n.items, path + '[]', depth + 1, covered)
    else if (!covered) throw Error(`缺少字段获取方式: ${path}`)
  }
  visit(schema, '', 0, false)
  if (matched !== Object.keys(rules).length) throw Error('acquisition 存在未知字段路径')
  return schema as { type: 'object'; properties: Record<string, object>; required?: string[]; additionalProperties: false }
}
