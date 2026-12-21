import { t } from '@/i18n'
import { StreamLanguage, type LanguageSupport } from '@codemirror/language'
import { entry } from './api'

type Loader = () => Promise<LanguageSupport | StreamLanguage<unknown>>
const languages: Record<string, [string, Loader]> = {
  md: ['Markdown', async () => (await import('@codemirror/lang-markdown')).markdown()],
  js: ['JavaScript', async () => (await import('@codemirror/lang-javascript')).javascript()],
  ts: ['TypeScript', async () => (await import('@codemirror/lang-javascript')).javascript({ typescript: true })],
  py: ['Python', async () => (await import('@codemirror/lang-python')).python()],
  json: ['JSON', async () => (await import('@codemirror/lang-json')).json()],
  yaml: ['YAML', async () => (await import('@codemirror/lang-yaml')).yaml()],
  html: ['HTML', async () => (await import('@codemirror/lang-html')).html()],
  xml: ['XML', async () => (await import('@codemirror/lang-xml')).xml()],
  css: ['CSS', async () => (await import('@codemirror/lang-css')).css()],
  sh: ['Shell', async () => StreamLanguage.define((await import('@codemirror/legacy-modes/mode/shell')).shell)],
}
const aliases = new Map(Object.entries({ markdown: 'md', yml: 'yaml', bash: 'sh', mjs: 'js', cjs: 'js', htm: 'html' }))
export function language(path: string): { title: string; load?: Loader } {
  if (path === entry) return { title: 'Markdown', load: async () => {
    const [{ yamlFrontmatter }, { markdown }] = await Promise.all([import('@codemirror/lang-yaml'), import('@codemirror/lang-markdown')])
    return yamlFrontmatter({ content: markdown() })
  } }
  const ext = path.split('.').pop()!.toLowerCase()
  const config = languages[aliases.get(ext) ?? ext]
  return Array.isArray(config) ? { title: config[0], load: config[1] } : { title: t('skills.plain') }
}
