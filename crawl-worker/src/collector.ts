import { createHash } from 'node:crypto'
import { mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { Type } from 'typebox'
import { createReadToolDefinition, loadSkills, type ExtensionAPI } from '@earendil-works/pi-coding-agent'
import type { Task } from './task.ts'
import { createSubmitter } from './records.ts'
import { openSink } from './sinks.ts'
import { resolveSkillRead, selectedSkills, textOperations } from './skills.ts'
import { loadTools } from './tools.ts'

function result(details: object) {
  return { content: [{ type: 'text' as const, text: JSON.stringify(details) }], details }
}

export default async function collector(pi: ExtensionAPI) {
  const dir = process.env.CRAWL_ATTEMPT_DIR!
  const task: Task = JSON.parse(readFileSync(join(dir, 'task.json'), 'utf8'))
  try {
    for (const tool of await loadTools(task)) pi.registerTool(tool)
  } catch (error) {
    // Pi can skip a failed extension. Reject the prompt explicitly before the first model call.
    pi.on('input', (_event, ctx) => {
      ctx.ui.notify(String(error), 'error')
      return { action: 'handled' }
    })
    return
  }
  const skills = selectedSkills(task)
  if (skills.length) {
    // Pi normally skips malformed entries with a warning. Stop before the first model request instead.
    pi.on('input', (_event, ctx) => {
      const catalog = loadSkills({
        cwd: ctx.cwd, agentDir: join(dir, 'pi'), includeDefaults: false, skillPaths: skills.map(s => s.path)
      })
      const invalid = skills.find(({ name, path }) => !catalog.skills.some(
        s => s.filePath === path && s.name === name && !s.disableModelInvocation
      ))
      if (invalid) {
        ctx.ui.notify('请检查 Skill 的 name、description 和模型可见性 ' + invalid.label, 'error')
        return { action: 'handled' }
      }
    })

    // The CLI leaves the generic reader disabled. Only this scoped replacement is activated.
    pi.registerTool({
      ...createReadToolDefinition(process.cwd()),
      label: '读取任务 Skill',
      description: 'Read a selected SKILL.md or its permitted UTF-8 references by absolute path. Versioned skills allow only Markdown under references/. Use offset/limit for long files.',
      promptSnippet: 'Read selected skill text as reference only. Never execute skill scripts.',
      promptGuidelines: [],
      async execute(id, input, signal, update, ctx) {
        const { path, info } = resolveSkillRead(skills, input.path)
        const reader = createReadToolDefinition(process.cwd(), { operations: textOperations(path) })
        const output = await reader.execute(id, { ...input, path }, signal, update, ctx)
        return { ...output, details: { ...output.details, skill: info } }
      }
    })
  }
  const submitter = createSubmitter(task, openSink(dir))
  pi.on('session_shutdown', () => submitter.close())
  pi.registerTool({
    name: 'submit_records',
    label: '批量提交',
    description: 'Submit 1–100 schema-valid records from one URL. Every acknowledged row counts, including repeats. Returns JSON receipt text.',
    exposure: 'codemode',
    parameters: Type.Object({
      sourceURL: Type.String(),
      records: Type.Array(Type.Record(Type.String(), Type.Unknown()), { minItems: 1, maxItems: 100 })
    }),
    async execute(_id, { sourceURL, records }, signal) {
      return result(await submitter.submit(records, sourceURL, signal))
    }
  })

  if (task.capabilities.tools.includes('upload_file')) {
    const folder = join(dir, 'artifacts')
    const { maxFileSizeMB, maxFiles } = task.limits
    pi.registerTool({
      name: 'upload_file',
      label: '保存文本附件',
      exposure: 'codemode',
      description: 'Save UTF-8 text locally. Returns JSON text containing ref, sha256 and size. Use ref in the record.',
      parameters: Type.Object({
        text: Type.String(),
        format: Type.Union([Type.Literal('html'), Type.Literal('txt'), Type.Literal('json')])
      }),
      async execute(_id, { text, format }, signal) {
        signal?.throwIfAborted()
        const size = Buffer.byteLength(text)
        if (maxFileSizeMB > 0 && size > maxFileSizeMB * 1024 * 1024) throw Error('附件超出大小限制')
        const sha256 = createHash('sha256').update(text).digest('hex')
        const file = sha256 + '.' + format
        mkdirSync(folder, { recursive: true })
        const files = readdirSync(folder)
        if (!files.includes(file)) {
          if (maxFiles > 0 && files.length >= maxFiles) throw Error('超出附件数量限制')
          writeFileSync(join(folder, file), text, { flag: 'wx' })
        }
        return result({ ref: 'artifacts/' + file, sha256, size })
      }
    })
  }
}
