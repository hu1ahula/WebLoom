export class ApiError extends Error {
  constructor(message: string, readonly status: number) { super(message) }
}

export async function request(path: string, options: RequestInit = {}) {
  const headers = new Headers(options.headers)
  if (options.body && !(options.body instanceof FormData)) headers.set('Content-Type', 'application/json')
  const stream = headers.get('Accept') === 'text/event-stream'
  const signals = options.signal ? [options.signal] : []
  if (!stream) signals.push(AbortSignal.timeout(25_000))
  let response: Response
  try {
    response = await fetch(`/api/${path}`, {
      ...options, headers, signal: AbortSignal.any(signals), redirect: 'error', cache: 'no-store', mode: 'same-origin',
    })
  } catch {
    throw new ApiError(options.method ? '操作结果未知，请刷新确认后再试' : '连接失败，请检查后端服务和网络', 0)
  }
  if (!response.ok) {
    if (response.status === 401 && !path.startsWith('auth/') && !options.signal?.aborted) {
      window.dispatchEvent(new Event('webloom:unauthorized'))
    }
    const body = await response.json().catch(() => null)
    throw new ApiError(body?.error || `请求失败（HTTP ${response.status}），请检查后端服务`, response.status)
  }
  return response
}

export async function api<T>(path: string, options?: RequestInit): Promise<T> {
  const response = await request(path, options)
  if (!response.headers.get('content-type')?.includes('application/json')) {
    throw new ApiError('未收到 API 数据，请检查 /api 代理配置', response.status)
  }
  return response.json()
}

export function message(error: unknown) {
  return error instanceof ApiError ? error.message : '读取数据失败，请重试'
}
