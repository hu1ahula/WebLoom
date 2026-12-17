import { defineTool } from '@earendil-works/pi-coding-agent'
import { Type } from 'typebox'

export default defineTool({
  name: 'resolve_url',
  label: '解析网页链接',
  description: 'Resolve an href against a page URL. Returns an absolute HTTP(S) URL as text without fetching it.',
  parameters: Type.Object({ baseURL: Type.String(), href: Type.String() }),
  async execute(_id, { baseURL, href }) {
    const url = new URL(href, baseURL)
    if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password)
      throw Error('仅支持不含凭证的 HTTP(S) 链接')
    return { content: [{ type: 'text', text: url.href }], details: {} }
  }
})
