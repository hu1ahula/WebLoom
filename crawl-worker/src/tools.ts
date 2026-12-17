import { lstatSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { Type } from 'typebox'
import type { ToolDefinition } from '@earendil-works/pi-coding-agent'
import type { Task } from './task.ts'

const library = fileURLToPath(new URL('../tools', import.meta.url))

// Only trusted, read-only tool packages belong here. Their code runs in the Pi process.
export async function loadTools(task: Task, base = library) {
  const tools: ToolDefinition[] = []
  for (const ref of task.capabilities.tools) {
    if (typeof ref === 'string') continue
    const { name, version } = ref
    const id = `${name}@${version}`
    const folder = join(base, name, version)
    const path = join(folder, 'tool.ts')
    if (![base, join(base, name), folder].every(dir => lstatSync(dir, { throwIfNoEntry: false })?.isDirectory()) ||
        !lstatSync(path, { throwIfNoEntry: false })?.isFile())
      throw Error('找不到指定的工具或路径包含链接 ' + id)

    let tool: ToolDefinition
    try {
      tool = (await import(pathToFileURL(path).href)).default
    } catch {
      throw Error('工具加载失败，请检查模块和依赖 ' + id)
    }
    if (tool?.name !== name || typeof tool.execute !== 'function' || !Type.IsObject(tool.parameters) ||
        typeof tool.label !== 'string' || !tool.label.trim() || typeof tool.description !== 'string' || !tool.description.trim())
      throw Error('工具定义无效或名称不匹配 ' + id)
    tools.push({ ...tool, exposure: 'codemode' })
  }
  return tools
}
