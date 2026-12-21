import { t, type Notice } from '@/i18n'
export class ApiError extends Error {
  constructor(readonly detail: Notice, readonly status: number) {
    super(typeof detail === 'function' ? detail() : detail)
  }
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
    const key = options.method ? 'common.unknownResult' : 'common.network'
    throw new ApiError(() => t(key), 0)
  }
  if (!response.ok) {
    if (response.status === 401 && !path.startsWith('auth/') && !options.signal?.aborted) {
      window.dispatchEvent(new Event('webloom:unauthorized'))
    }
    const body = await response.json().catch(() => null)
    const { status } = response
    throw new ApiError(body?.error || (() => t('common.http', { status })), status)
  }
  return response
}

export async function api<T>(path: string, options?: RequestInit): Promise<T> {
  const response = await request(path, options)
  if (!response.headers.get('content-type')?.includes('application/json')) {
    throw new ApiError(() => t('common.noResponse'), response.status)
  }
  return response.json()
}

export function message(error: unknown) {
  if (!(error instanceof ApiError)) return t('common.readError')
  return typeof error.detail === 'function' ? error.detail() : error.detail
}
