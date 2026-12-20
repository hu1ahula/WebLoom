import { isUtf8 } from 'node:buffer'
import { realpathSync, statSync } from 'node:fs'
import { readFile } from 'node:fs/promises'
import { dirname, isAbsolute, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import type { Task } from './task.ts'

const library = fileURLToPath(new URL('../skills/', import.meta.url))

function isRegularFile(path: string) {
  const stat = statSync(path, { throwIfNoEntry: false })
  return stat?.isFile() && stat.nlink === 1 && relative(path, realpathSync.native(path)) === ''
}

// Keep Pi's explicit --skill paths and the reader's permissions in sync.
export function selectedSkills(task: Task, base = library) {
  const { skills } = task.capabilities
  if (!skills.length) return []
  const root = realpathSync.native(base)
  return skills.map(item => {
    const { name, version } = typeof item === 'string' ? { name: item, version: undefined } : item
    const path = join(root, name, version ?? '', 'SKILL.md')
    const label = version ? `${name}@${version}` : name
    if (!isRegularFile(path)) throw Error('找不到指定的 Skill 文件或路径包含链接 ' + label)
    return { name, version, label, path }
  })
}

export function resolveSkillRead(skills: ReturnType<typeof selectedSkills>, requested: string) {
  const path = resolve(requested)
  for (const skill of skills) {
    const file = relative(dirname(skill.path), path)
    if (!file || isAbsolute(file) || file.includes(':') || file.split(sep).some(s => s.startsWith('.'))) continue
    if (skill.version && file !== 'SKILL.md' && !(file.startsWith('references' + sep) && file.endsWith('.md'))) continue
    if (!isRegularFile(path)) break
    return { path, info: { name: skill.name, version: skill.version, file: file.split(sep).join('/') } }
  }
  throw Error('只允许读取任务所选 Skill 内的授权文本文件')
}

// Bind Pi's reader to the already authorized path, even if Pi normalizes the
// input. Do not enable its image decoding or return binary data to the model.
export function textOperations(path: string) {
  async function access(actual: string) {
    if (actual !== path || !isRegularFile(actual)) throw Error('Skill 文件路径无效')
  }
  return { access, async readFile(actual: string) {
    await access(actual)
    const data = await readFile(actual)
    if (!isUtf8(data) || data.toString('ascii', 0, 5) === '%PDF-' ||
      data.some(b => b < 32 && b !== 9 && b !== 10 && b !== 12 && b !== 13)) {
      throw Error('仅支持读取 UTF-8 文本文件')
    }
    return data
  } }
}
