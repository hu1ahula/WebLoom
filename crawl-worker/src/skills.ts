import { realpathSync, statSync } from 'node:fs'
import { dirname, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import type { Task } from './task.ts'

const library = fileURLToPath(new URL('../skills/', import.meta.url))

function isRegularFile(path: string) {
  return statSync(path, { throwIfNoEntry: false })?.isFile() && relative(path, realpathSync.native(path)) === ''
}

// Keep Pi's explicit --skill paths and the reader's permissions in sync.
export function selectedSkills(task: Task, base = library) {
  const { skills } = task.capabilities
  if (!skills.length) return []
  const root = realpathSync.native(base)
  return skills.map(({ name, version }) => {
    const path = join(root, name, version, 'SKILL.md')
    if (!isRegularFile(path))
      throw Error('找不到指定的 Skill 文件或路径包含链接 ' + name + '@' + version)
    return { name, version, path }
  })
}

export function resolveSkillRead(skills: ReturnType<typeof selectedSkills>, requested: string) {
  const path = resolve(requested)
  for (const skill of skills) {
    const file = relative(dirname(skill.path), path)
    if (file !== 'SKILL.md' && !(file.startsWith('references' + sep) && file.endsWith('.md'))) continue
    if (!isRegularFile(path)) break
    return { path, info: { name: skill.name, version: skill.version, file } }
  }
  throw Error('只允许读取任务所选 Skill 的 SKILL.md 及 references 下的 Markdown 文件')
}
