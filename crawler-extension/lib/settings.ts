export interface Settings {
  base: string
  model: string
  key: string
  remember: boolean
}

export function endpoint(base: string) {
  const url = new URL(base)
  if (!['https:', 'http:'].includes(url.protocol) || url.username || url.password || url.search || url.hash) {
    throw new Error('请填写不含凭证、参数或片段的 HTTP(S) Base URL。')
  }
  return { base: url.href.replace(/\/+$/, ''), origin: `${url.protocol}//${url.hostname}/*` }
}

export async function loadSettings(): Promise<Settings> {
  const { config } = await chrome.storage.local.get<{ config?: Settings }>('config')
  const { credential } = await chrome.storage.session.get<{ credential?: Pick<Settings, 'base' | 'key'> }>('credential')
  const base = config?.base ?? ''
  const remember = Boolean(config?.remember)
  return { base, model: config?.model ?? '', remember,
    key: (remember ? config?.key : credential?.base === base ? credential?.key : '') ?? '' }
}

export async function saveSettings(input: Settings) {
  const { base, origin } = endpoint(input.base.trim())
  const model = input.model.trim(), key = input.key.trim(), remember = input.remember
  if (!model || !key || /[\r\n]/.test(key)) throw new Error('请填写模型名称和有效的 API Key。')
  if (!await chrome.permissions.request({ origins: [origin] })) throw new Error('未授予模型接口访问权限，请重新保存设置。')
  await chrome.storage.local.set({ config: { base, model, remember, ...(remember ? { key } : {}) } })
  if (remember) await chrome.storage.session.remove('credential')
  else await chrome.storage.session.set({ credential: { base, key } })
  return { base, model, key, remember }
}
