import { useAuthStore } from '../stores/auth'
import { reportError } from '../utils/error-reporter'

export class ApiError extends Error {
  status: number
  payload?: unknown

  constructor(message: string, status: number, payload?: unknown) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.payload = payload
  }
}

type ApiErrorBody = { error?: string }

const API_BASE = (import.meta.env.VITE_API_BASE as string | undefined) ?? '/api'

let refreshAttempt: { refreshToken: string; promise: Promise<string | null> } | undefined

async function tryRefresh(token: string | null, refreshToken: string | null): Promise<string | null> {
  const auth = useAuthStore()
  if (!refreshToken || auth.refreshToken !== refreshToken) return null
  if (auth.token !== token) return auth.token
  if (refreshAttempt?.refreshToken === refreshToken) return refreshAttempt.promise

  const promise = (async () => {
    const res = await fetch(`${API_BASE}/account/refresh`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ refresh_token: refreshToken }),
    })
    if (res.status === 401) return null
    if (!res.ok) throw new ApiError('暂时无法刷新登录状态', res.status)

    const data: { token?: string } = await res.json()
    if (!data.token) throw new ApiError('刷新登录状态失败', res.status)
    if (auth.refreshToken !== refreshToken) return null
    if (auth.token === token) {
      auth.setToken(data.token)
    }
    return auth.token
  })()
  refreshAttempt = { refreshToken, promise }
  try {
    return await promise
  } finally {
    if (refreshAttempt?.promise === promise) refreshAttempt = undefined
  }
}

async function request(path: string, init: RequestInit, authRequired = false): Promise<Response> {
  const auth = useAuthStore()
  const refreshToken = auth.refreshToken
  let token = auth.token

  if (authRequired && !token) {
    throw new ApiError('需要先登录（缺少 token）', 401)
  }

  const headers = new Headers(init.headers)
  const send = () => {
    if (token) headers.set('Authorization', `Bearer ${token}`)
    return fetch(`${API_BASE}${path}`, { ...init, headers })
  }

  let res = await send()
  if (res.status === 401 && path !== '/account/refresh') {
    init.signal?.throwIfAborted()
    const newToken = await tryRefresh(token, refreshToken).catch((error: unknown) => {
      void res.body?.cancel().catch(() => {})
      throw error
    })
    if (newToken) {
      void res.body?.cancel().catch(() => {})
      init.signal?.throwIfAborted()
      token = newToken
      res = await send()
    }
  }
  init.signal?.throwIfAborted()
  if (res.status === 401 && auth.token === token && auth.refreshToken === refreshToken) auth.clearTokens()
  return res
}

type RequestOptions = { authRequired?: boolean; signal?: AbortSignal }

export async function postJson<T>(path: string, body: unknown, options?: RequestOptions): Promise<T> {
  const res = await request(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body ?? {}),
    signal: options?.signal,
  }, options?.authRequired)
  return handleResponse<T>(res, path)
}

export async function postForm<T>(path: string, body: FormData, options?: RequestOptions): Promise<T> {
  const res = await request(path, { method: 'POST', body, signal: options?.signal }, options?.authRequired)
  return handleResponse<T>(res, path)
}

export async function openEventStream(path: string, signal: AbortSignal) {
  const res = await request(path, { headers: { Accept: 'text/event-stream' }, signal }, true)
  if (!res.ok || !res.headers.get('Content-Type')?.startsWith('text/event-stream') || !res.body) {
    void res.body?.cancel().catch(() => {})
    throw new ApiError('无法连接实时通知', res.status)
  }
  return res.body
}

async function handleResponse<T>(res: Response, path: string): Promise<T> {
  const text = await res.text()
  let data: unknown = null
  if (text) {
    try { data = JSON.parse(text) } catch { data = text }
  }

  if (!res.ok) {
    const msg = data && typeof data === 'object' && (data as ApiErrorBody).error
      ? String((data as ApiErrorBody).error)
      : `请求失败 (${res.status})`
    const apiErr = new ApiError(msg, res.status, data)
    reportError(apiErr, { path, status: res.status })
    throw apiErr
  }

  return data as T
}
