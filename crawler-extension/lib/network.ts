const secret = /password|passwd|authorization|token|cookie|sessionid|api[_-]?key|secret|credential|signature/i
export function publicURL(input: string) {
  const url = new URL(input)
  url.username = url.password = ''
  // Preserve hash-based SPA routes while dropping fragments containing credentials.
  if (secret.test(url.hash)) url.hash = ''
  for (const key of [...url.searchParams.keys()]) if (secret.test(key)) url.searchParams.set(key, '[hidden]')
  return url.href
}

type ResponseInfo = { id: string; url: string; status: number; mime: string }
export class NetworkLog {
  private records = new Map<string, ResponseInfo>()
  clear() { this.records.clear() }
  add(id: string, response: { url: string; status: number; mimeType: string }) {
    if (!/^https?:\/\//.test(response.url)) return
    const { url, status, mimeType } = response
    this.records.set(id, { id, url: publicURL(url), status, mime: mimeType })
    if (this.records.size > 100) this.records.delete(this.records.keys().next().value!)
  }
  list() { return [...this.records.values()] }
  canRead(id: string) { return /json|^text\//i.test(this.records.get(id)?.mime ?? '') }
}

export function responseText({ body, base64Encoded }: { body: string; base64Encoded: boolean }) {
  if (body.length > 1_000_000) throw Error('响应过大，请改用页面观察。')
  const text = base64Encoded ? new TextDecoder().decode(Uint8Array.from(atob(body), c => c.charCodeAt(0))) : body
  try {
    return JSON.stringify(JSON.parse(text), (key, value) => secret.test(key) ? '[hidden]' : value)
  } catch { return text }
}
