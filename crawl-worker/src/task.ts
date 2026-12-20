import { isDeepStrictEqual } from 'node:util'
import { z } from 'zod'
import { checkOutput } from './schema.ts'

const name = z.string().regex(/^[a-zA-Z0-9][a-zA-Z0-9._-]{0,99}$/)
const builtins = z.enum(['submit_records', 'upload_file'])
const reserved = new Set([...builtins.options, 'codemode', 'read', 'write', 'edit', 'bash', 'powershell',
  'grep', 'find', 'ls', 'tool_search', 'constructor', 'then'])
const mountedTool = z.strictObject({
  name: z.string().regex(/^[a-z][a-z0-9_]{0,63}$/).refine(
    id => !reserved.has(id) && !id.startsWith('mcp__'), '不能覆盖内置工具或 MCP 工具'),
  version: name.regex(/[^.]$/)
})
const positive = z.number().int().positive()
const limit = z.number().int().nonnegative() // Explicit zero disables this limit.
const field = z.strictObject({
  name: z.string().regex(/^[a-zA-Z][a-zA-Z0-9_]{0,63}$/),
  type: z.enum(['string', 'integer', 'number', 'boolean', 'array']),
  required: z.boolean(),
  description: z.string(),
  acquisition: z.string().min(1)
})

const taskInput = z.strictObject({
  metadata: z.strictObject({
    taskId: name,
    runId: name,
    createdAt: z.iso.datetime({ offset: true }),
    // Accept legacy task files without carrying these fields into the run snapshot.
    attemptId: name.optional(),
    templateId: name.optional(),
    templateVersion: positive.optional()
  }),
  instruction: z.strictObject({
    name: z.string().min(1),
    goal: z.string().min(1),
    entryURLs: z.array(z.url({ protocol: /^https?$/ })).max(10),
    allowedHosts: z.array(z.string().min(1)).default([]),
    scope: z.string().min(1),
    strategy: z.string().min(1),
    completionCriteria: z.string().min(1)
  }),
  parameters: z.record(z.string(), z.json()).default({}),
  output: z.strictObject({
    datasetId: name,
    recordDescription: z.string().min(1),
    // Queued snapshots from before migration 003 are still valid inputs.
    schemaVersion: positive.optional(),
    identityFields: z.array(name).optional(),
    fields: z.array(field).min(1).optional(),
    jsonSchema: z.unknown().optional(),
    acquisition: z.record(z.string(), z.string()).optional()
  }),
  capabilities: z.strictObject({
    browser: z.strictObject({
      enabled: z.boolean(),
      profile: z.literal('default').default('default'),
      snapshotMode: z.enum(['full', 'none']).default('full')
    }),
    tools: z.array(z.union([builtins, mountedTool])).default(['submit_records']),
    environment: z.array(z.string().min(1)).default([]),
    skills: z.array(z.union([
      z.string().max(64).regex(/^[a-z0-9]+(?:-[a-z0-9]+)*$/),
      z.strictObject({ name, version: name }) // Legacy CLI: versioned directory, Markdown references only.
    ])).default([])
  }),
  model: z.strictObject({
    profile: z.literal('default-model').default('default-model'),
    thinkingLevel: z.enum(['off','minimal','low','medium','high']).default('off')
  }).prefault({}),
  limits: z.strictObject({
    timeoutSeconds: limit.max(86400).default(300),
    maxRecords: limit.max(100000).default(100),
    maxTurns: limit.default(30),
    maxTokens: limit.default(250000),
    maxFiles: limit.default(50),
    maxFileSizeMB: limit.max(100).default(5)
  }).prefault({}),
  checkpoint: z.null().default(null)
})

export function prepareTask(input: unknown) {
  const task = taskInput.parse(input)
  const { datasetId, recordDescription, fields } = task.output
  const { tools, skills, environment } = task.capabilities
  if (new Set(environment).size !== environment.length) throw Error('同一任务中每个环境变量只能指定一次')
  if (!tools.includes('submit_records')) throw Error('采集任务需要 submit_records')
  if (new Set(tools.map(tool => typeof tool === 'string' ? tool : tool.name)).size !== tools.length)
    throw Error('同一任务中每个工具名称只能指定一次')
  if (new Set(skills.map(s => typeof s === 'string' ? s : s.name)).size !== skills.length) throw Error('同一任务中每个 Skill 名称只能指定一次')
  const { entryURLs, allowedHosts } = task.instruction
  if (task.capabilities.browser.enabled && !entryURLs.length) throw Error('浏览器任务缺少入口')
  for (const entry of entryURLs) {
    const url = new URL(entry)
    if (url.username || url.password) throw Error('请勿在入口网址中填写凭证')
    if (allowedHosts.length && !allowedHosts.includes(url.hostname)) throw Error('入口超出 allowedHosts')
  }
  let { jsonSchema: schema, acquisition } = task.output
  // Only pre-004 snapshots and local legacy templates carry fields.
  if (fields) {
    if (acquisition) throw Error('旧 fields 与 acquisition 不能同时指定')
    if (new Set(fields.map(f => f.name)).size !== fields.length) throw Error('输出字段名重复')
    const legacy = {
      type: 'object', additionalProperties: false,
      required: fields.filter(f => f.required).map(f => f.name),
      properties: Object.fromEntries(fields.map(f => [f.name, {
        type: f.type, description: f.description,
        ...(f.type === 'array' ? { items: { type: 'string' } } : {}),
        ...(f.type === 'string' && f.required ? { minLength: 1 } : {})
      }]))
    }
    if (schema !== undefined && !isDeepStrictEqual(legacy, schema)) throw Error('jsonSchema 与字段定义不一致')
    schema = legacy
    acquisition = Object.fromEntries(fields.map(f => [f.name, f.acquisition]))
  }
  if (!acquisition) throw Error('缺少 output.acquisition')
  const jsonSchema = checkOutput(schema, acquisition)
  const { taskId, runId, createdAt } = task.metadata
  return { ...task, metadata: { taskId, runId, createdAt },
    output: { datasetId, recordDescription, jsonSchema, acquisition } }
}
export type Task = ReturnType<typeof prepareTask>
