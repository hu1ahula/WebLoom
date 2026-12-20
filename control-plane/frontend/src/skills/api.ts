import { api, request } from '@/lib/api'

export interface Skill {
  name: string; description: string; valid: boolean; issues: string[]; updatedAt: string | null
}
export interface FileNode {
  name: string; path: string; type: 'file' | 'directory'; size: number; children?: FileNode[]
}
export interface Document { path: string; content: string; hash: string; size: number }
export const entry = 'SKILL.md'
export const skillPath = (name: string) => `skills/${encodeURIComponent(name)}`
export const editPath = (name: string) => `/${skillPath(name)}/edit`
export const readFile = (name: string, path: string, signal: AbortSignal) =>
  api<Document>(`${skillPath(name)}/files?${new URLSearchParams({ path })}`, { signal })

export function importSkill(file: File) {
  const body = new FormData()
  body.append('file', file)
  return api<Skill>('skills/import', { method: 'POST', body })
}

export async function download(name: string, path?: string) {
  const resource = path ? `download?${new URLSearchParams({ path })}` : 'export'
  const response = await request(`${skillPath(name)}/${resource}`)
  const link = document.createElement('a')
  link.href = URL.createObjectURL(await response.blob())
  link.download = path?.split('/').pop() || `${name}.zip`
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 1000)
}
