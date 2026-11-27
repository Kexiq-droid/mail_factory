const API_BASE = ''
let csrfToken = ''

export class ApiError extends Error {
  status: number
  code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

export function setCsrfToken(token: string) {
  csrfToken = token
}

type RequestOptions = {
  method?: string
  body?: unknown
  signal?: AbortSignal
  headers?: Record<string, string>
}

export async function api<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json', ...options.headers }
  if (options.body !== undefined && !(options.body instanceof FormData)) {
    headers['Content-Type'] = 'application/json'
  }
  if (options.method && !['GET', 'HEAD'].includes(options.method.toUpperCase())) {
    headers['X-CSRF-Token'] = csrfToken
  }
  const response = await fetch(API_BASE + path, {
    method: options.method ?? 'GET',
    body:
      options.body === undefined
        ? undefined
        : options.body instanceof FormData
          ? options.body
          : JSON.stringify(options.body),
    headers,
    credentials: 'same-origin',
    signal: options.signal,
  })
  if (response.status === 401) {
    window.dispatchEvent(new CustomEvent('mailpilot:unauthorized'))
  }
  if (!response.ok) {
    let code = 'http_error'
    let message = `Ошибка ${response.status}`
    try {
      const data = (await response.json()) as { error?: string; code?: string }
      if (data.error) message = data.error
      if (data.code) code = data.code
    } catch {
      // Keep the generic message if the server did not return JSON.
    }
    throw new ApiError(response.status, code, message)
  }
  if (response.status === 204) return undefined as T
  const contentType = response.headers.get('content-type') ?? ''
  if (!contentType.includes('application/json')) {
    return (await response.text()) as T
  }
  return (await response.json()) as T
}

export const get = <T>(path: string, signal?: AbortSignal) => api<T>(path, { signal })
export const post = <T>(path: string, body?: unknown) => api<T>(path, { method: 'POST', body })
export const put = <T>(path: string, body?: unknown) => api<T>(path, { method: 'PUT', body })
export const del = <T>(path: string, body?: unknown) => api<T>(path, { method: 'DELETE', body })

export function qs(params: Record<string, string | number | boolean | null | undefined>): string {
  const search = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null || value === '') continue
    search.set(key, String(value))
  }
  const encoded = search.toString()
  return encoded ? `?${encoded}` : ''
}
