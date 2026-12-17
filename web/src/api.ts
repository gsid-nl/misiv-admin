import { ref } from 'vue'

// Everything the page asks goes to misiv-admin under /api. What starts with
// /api/v1 is the administration API of Misiv server, which misiv-admin passes
// on with its own key; the page never sees that key.

export interface Session {
  name: string
  version: string
}

// Who is logged in; null shows the login form. A 401 from any call clears it.
export const session = ref<Session | null>(null)

export class ApiError extends Error {
  status: number
  code: string
  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  // misiv-admin takes a change only with this header, which another site
  // cannot send without asking first (CORS).
  if (method !== 'GET') headers['X-Misiv-Admin'] = '1'
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  let res: Response
  try {
    res = await fetch(path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body), credentials: 'same-origin' })
  } catch {
    throw new ApiError(0, 'offline', 'misiv-admin does not answer')
  }
  if (res.status === 204) return undefined as T
  const text = await res.text()
  let data: unknown = null
  try {
    data = text ? JSON.parse(text) : null
  } catch {
    // Not JSON: an error page of a proxy in between.
  }
  if (!res.ok) {
    if (res.status === 401 && path !== '/api/login') session.value = null
    const err = (data ?? {}) as { error?: string; message?: string }
    throw new ApiError(res.status, err.error ?? 'failed', err.message ?? `${res.status} ${res.statusText}`)
  }
  return data as T
}

const get = <T>(path: string) => call<T>('GET', path)

export const login = (name: string, password: string) => call<Session>('POST', '/api/login', { name, password })
export const logout = () => call<void>('POST', '/api/logout')
export const me = () => get<Session>('/api/me')

export interface Server {
  hostname: string
  version: string
  sends: boolean
}
export const server = () => get<Server>('/api/v1/server')

// Statistics: a number per counter name; a counter that is 0 is left out.
export type Counts = Record<string, number>

export interface StatDays {
  from: string
  to: string
  domain: string | null
  totals: Counts
  days: { day: string; counts: Counts }[]
}

export interface StatMinutes {
  from: string
  to: string
  minutes: { minute: string; counts: Counts }[]
}

export interface StatDomains {
  from: string
  to: string
  domains: { domain: string; counts: Counts }[]
}

function query(q: Record<string, string | undefined>): string {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(q)) if (v) p.set(k, v)
  const s = p.toString()
  return s ? `?${s}` : ''
}

export const statDays = (from: string, to: string, domain?: string) => get<StatDays>(`/api/v1/stats${query({ from, to, domain })}`)
export const statMinutes = (from: string, to: string) => get<StatMinutes>(`/api/v1/stats/minutes${query({ from, to })}`)
export const statDomains = (from: string, to: string) => get<StatDomains>(`/api/v1/stats/domains${query({ from, to })}`)

// The queue: what goes out and is not everywhere yet.
export interface Recipient {
  address: string
  reply: string | null
  server: string | null
}

export interface Delivery {
  domain: string
  attempts: number
  nextAttemptAt: string
  recipients: Recipient[]
}

export interface Waiting {
  id: number
  account: string | null
  sender: string
  forwardedFor: string | null
  sizeBytes: number
  createdAt: string
  deliveries: Delivery[]
}

export interface QueueTotals {
  messages: number
  accounts: { account: string; messages: number; oldestAt: string }[]
  domains: { domain: string; messages: number; oldestAt: string }[]
}

export interface Failed {
  name: string
  kind: 'in' | 'out'
  sizeBytes: number
  createdAt: string
  failedAt: string
  reason: string
  sender: string | null
  recipients: string[]
}

export const queue = (after?: string) => get<{ messages: Waiting[]; next: string | null }>(`/api/v1/queue${query({ after })}`)
export const queueTotals = () => get<QueueTotals>('/api/v1/queue/totals')
export const retryWaiting = (id: number) => call<unknown>('POST', `/api/v1/queue/${id}/retry`)
export const removeWaiting = (id: number) => call<void>('DELETE', `/api/v1/queue/${id}`)

export const failed = () => get<{ messages: Failed[] }>('/api/v1/queue/failed')
export const retryFailed = (name: string) => call<unknown>('POST', `/api/v1/queue/failed/${encodeURIComponent(name)}/retry`)
export const removeFailed = (name: string) => call<void>('DELETE', `/api/v1/queue/failed/${encodeURIComponent(name)}`)
