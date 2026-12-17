import { isInteger, isLosslessNumber, parse } from 'lossless-json'

export const types = ['string', 'integer', 'number', 'boolean', 'object', 'array'] as const
export type Kind = typeof types[number]
export type Schema = {
  type: Kind; title?: string; description?: string; enum?: (string | number | boolean)[]
  properties?: Record<string, Schema>; required?: string[]; 'x-order'?: string[]; additionalProperties?: false
  items?: Schema; minLength?: number; maxLength?: number; minimum?: number; maximum?: number; minItems?: number; maxItems?: number
}
export type Input = { name: string; description: string; jsonSchema: Schema }
export type Dataset = Input & {
  id: string; createdAt: string; updatedAt: string; locked: boolean; totalCount: number; taskCount: number
}
export type Task = { id: string; name: string; enabled: boolean; createdAt: string; totalCount: number }
export const dataLink = (id: string) => ({ path: '/data', query: { datasetId: id } })
export const copyLink = (id: string) => ({ path: '/datasets/new', query: { copyFrom: id } })
export const fieldName = /^[a-zA-Z][a-zA-Z0-9_]{0,63}$/
export const keys = (s: Schema) => s['x-order'] ?? Object.keys(s.properties ?? {})
export function rows(s: Schema, prefix = '', depth = 0) {
  const result: { path: string; node: Schema; required: boolean; type: string; depth: number }[] = []
  for (const name of keys(s)) {
    const node = s.properties![name]!, path = prefix + name
    let item = node, suffix = ''
    while (item.items) { item = item.items; suffix += '[]' }
    result.push({ path, node, required: !!s.required?.includes(name), type: item.type + suffix, depth })
    if (item.type === 'object') result.push(...rows(item, path + suffix + '.', depth + 1))
  }
  return result
}

// Only the editing buffer needs ordered rows with incomplete / duplicate names.
export type Field = {
  key: symbol; name: string; type: Kind; required: boolean; title: string; description: string
  children: Field[]; item?: Field; min: string; max: string; choices: string
}
export function blank(type: Kind = 'string', name = ''): Field {
  return { key: Symbol(), name, type, required: true, title: '', description: '', children: [], min: '', max: '', choices: '',
    item: type === 'array' ? blank() : undefined }
}
export const bounds = {
  string: ['minLength', 'maxLength'], integer: ['minimum', 'maximum'], number: ['minimum', 'maximum'],
  array: ['minItems', 'maxItems'], boolean: [], object: []
} as const
const object = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v) && !isLosslessNumber(v)
function fail(path: string, msg: string): never { throw Error(`${path}：${msg}`) }
function parseSource(text: string) {
  return parse(text, null, { parseNumber: value => {
    const n = Number(value)
    if (!Number.isFinite(n) || Math.abs(n) > Number.MAX_SAFE_INTEGER) throw Error('约束数值超出安全范围')
    return n
  }, onDuplicateKey: ({ key }) => { throw Error(`重复的键：${key}`) } })
}
export function fromSchema(s: Schema, name = '', path = '$', depth = 0): Field {
  if (depth > 10) fail(path, '嵌套超过 10 层')
  if (!object(s) || !types.includes(s.type) || (!depth && s.type !== 'object')) fail(path, '类型无效，根节点须为 object')
  const field = blank(s.type, name)
  const allowed = ['type', 'title', 'description', ...bounds[s.type]]
  for (const k of ['title','description'] as const) {
    if (s[k] !== undefined && typeof s[k] !== 'string') fail(path, `${k} 必须为字符串`)
    field[k] = s[k] ?? ''
  }
  if (s.type === 'object') {
    allowed.push('properties','required','additionalProperties','x-order')
    if (!object(s.properties) || s.additionalProperties !== false) fail(path, '请定义 properties 和 additionalProperties: false')
    const names = keys(s)
    for (const k of ['required','x-order'] as const) {
      const list = s[k]
      if (list !== undefined && (!Array.isArray(list) || new Set(list).size !== list.length ||
        list.some(key => typeof key !== 'string' || !Object.hasOwn(s.properties!, key)))) fail(path, `${k} 有重复或未知字段`)
    }
    if (names.length !== Object.keys(s.properties).length) fail(path, 'x-order 应包含所有字段')
    field.children = names.map(key => ({ ...fromSchema(s.properties![key]!,key,`${path}.${key}`,depth+1), required: !!s.required?.includes(key) }))
  } else if (s.type === 'array') {
    allowed.push('items')
    field.item = fromSchema(s.items!, '', path+'[]', depth+1)
  } else {
    allowed.push('enum')
    if (s.enum !== undefined) field.choices = JSON.stringify(s.enum)
  }
  for (const k of Object.keys(s)) if (!allowed.includes(k)) fail(path, `不支持 ${k}`)
  bounds[s.type].forEach((k,i) => {
    if (s[k] !== undefined && typeof s[k] !== 'number') fail(path, `${k} 必须为数字`)
    field[i ? 'max' : 'min'] = String(s[k] ?? '')
  })
  return field
}

export function toSchema(root: Field): Schema {
  let count = 0
  function visit(f: Field, path: string, depth: number): Schema {
    if (depth > 10) fail(path,'嵌套超过 10 层')
    const s: Schema = { type: f.type }
    if (f.title) s.title = f.title
    if ([...f.title].length > 100) fail(path,'显示名超过 100 字')
    if (f.description) s.description = f.description
    if (s.type === 'object') {
      if (!f.children.length) fail(path,'请至少添加一个字段')
      count += f.children.length
      if (count > 4096) fail(path,'字段超过 4096 个')
      s.additionalProperties = false
      const props: Record<string,Schema> = Object.create(null)
      for (const [i,child] of f.children.entries()) {
        if (!fieldName.test(child.name)) fail(path,`第 ${i+1} 行字段名须以英文字母开头，仅含字母、数字或下划线，最多 64 位`)
        if (Object.hasOwn(props,child.name)) fail(path,`字段名 ${child.name} 重复`)
        props[child.name] = visit(child,`${path}.${child.name}`,depth+1)
      }
      s.properties = props
      s['x-order'] = Object.keys(props)
      const required = f.children.filter(child => child.required).map(child => child.name)
      if (required.length) s.required = required
    } else if (s.type === 'array') {
      s.items = visit(f.item!,path+'[]',depth+1)
    } else if (f.choices.trim()) {
      const values = parseSource(f.choices)
      if (!Array.isArray(values) || !values.length || new Set(values).size !== values.length || values.some(v =>
        s.type === 'integer' ? !Number.isSafeInteger(v) : typeof v !== s.type)) fail(path,'枚举须为非空、同类型、无重复的 JSON 数组')
      s.enum = values
    }
    bounds[f.type].forEach((key,i) => {
      const value = (i ? f.max : f.min).trim()
      if (!value) return
      const n = Number(value)
      if (!Number.isFinite(n) || Math.abs(n)>Number.MAX_SAFE_INTEGER ||
        (!['number','integer'].includes(f.type) && (n < 0 || !Number.isInteger(n)))) fail(path,`${key} 无效`)
      s[key] = n
    })
    if (f.min.trim() && f.max.trim() && Number(f.min)>Number(f.max)) fail(path,'下限不能大于上限')
    return s
  }
  return visit(root,'$',0)
}
export function readSchema(text: string) {
  const root = fromSchema(parseSource(text) as Schema)
  toSchema(root)
  return root
}

// Infer from every element; absent properties are optional. Sample values stay local.
export function inferFields(sample: string): Field[] {
  let value: unknown
  try { value = parse(sample) } catch { throw Error('JSON 格式有误，请检查引号、逗号和重复键') }
  if (!object(value)) throw Error('请粘贴一条非空 JSON 对象')
  let count = 0
  function infer(values: unknown[], name: string, path: string, depth: number): Field {
    if (depth>10) fail(path,'嵌套超过 10 层')
    if (values.some(v => v == null)) fail(path,'无法从 null 推断类型，请提供非空示例')
    if (values.every(isLosslessNumber)) return blank(values.every(v => isInteger(v.toString())) ? 'integer' : 'number', name)
    if (values.every(v => typeof v === 'string')) return blank('string', name)
    if (values.every(v => typeof v === 'boolean')) return blank('boolean', name)
    if (values.every(Array.isArray)) {
      const items: unknown[] = values.flat()
      if (!items.length) fail(path,'空数组缺少元素示例')
      return { ...blank('array',name), item: infer(items,'',path+'[]',depth+1) }
    }
    if (!values.every(object)) fail(path,'元素类型不一致，请指定统一类型')
    const groups = new Map<string,unknown[]>()
    for (const v of values) for (const [key,child] of Object.entries(v)) {
      if (!groups.has(key)) groups.set(key,[])
      groups.get(key)!.push(child)
    }
    count += groups.size
    if (count > 4096) fail(path,'字段超过 4096 个')
    if (!groups.size) fail(path,'空对象缺少字段示例')
    const field = blank('object',name)
    field.children = [...groups].map(([key,items]) => ({ ...infer(items,key,`${path}.${key}`,depth+1), required: items.length===values.length }))
    return field
  }
  return infer([value],'','$',0).children
}
