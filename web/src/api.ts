import { ref } from 'vue'
import { createPasskey, usePasskey, type CreationOptions, type RequestOptions } from './webauthn'

// Everything the page asks goes to misiv-admin under api/, relative to the
// page, so it also works behind a web server that puts it in a folder
// (https://mail.example.com/misiv-admin/). What starts with
// /api/v1 is the administration API of Misiv server, which misiv-admin passes
// on with its own key; the page never sees that key.

export interface Session {
  name: string
  version: string
  lessormq?: boolean // LessorMQ is set up, so its page is there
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

// call asks misiv-admin. A body is sent as JSON, or as it is with a type.
async function call<T>(method: string, path: string, body?: unknown, type?: string): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  // misiv-admin takes a change only with this header, which another site
  // cannot send without asking first (CORS).
  if (method !== 'GET') headers['X-Misiv-Admin'] = '1'
  if (body !== undefined) headers['Content-Type'] = type ?? 'application/json'
  const sent = body === undefined ? undefined : type ? (body as BodyInit) : JSON.stringify(body)
  let res: Response
  try {
    res = await fetch(path, { method, headers, body: sent, credentials: 'same-origin' })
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
    if (res.status === 401 && !path.startsWith('api/login')) session.value = null
    // Misiv server and misiv-admin say error and message; LessorMQ code and detail (RFC 9457).
    const err = (data ?? {}) as { error?: string; message?: string; code?: string; detail?: string; title?: string }
    throw new ApiError(res.status, err.error ?? err.code ?? 'failed', err.message ?? err.detail ?? err.title ?? `${res.status} ${res.statusText}`)
  }
  return data as T
}

const get = <T>(path: string) => call<T>('GET', path)

// A login, and a passkey made with a link of misiv-admin user:add (or user:passkey): the server
// asks, the browser answers with the passkey, and the server logs in.
export async function login(): Promise<Session> {
  const b = await call<{ ceremony: string; options: RequestOptions }>('POST', 'api/login/begin')
  const credential = await usePasskey(b.options)
  return call<Session>('POST', 'api/login/finish', { ceremony: b.ceremony, credential })
}

export interface PasskeyFor {
  ceremony: string
  options: CreationOptions
  name: string
}
export const passkeyFor = (link: string) => call<PasskeyFor>('POST', 'api/passkey/begin', { link })
export async function makePasskey(p: PasskeyFor): Promise<Session> {
  const credential = await createPasskey(p.options)
  return call<Session>('POST', 'api/passkey/finish', { ceremony: p.ceremony, credential })
}
export const logout = () => call<void>('POST', 'api/logout')
export const me = () => get<Session>('api/me')

export interface Server {
  hostname: string
  version: string
  sends: boolean
}
export const server = () => get<Server>('api/v1/server')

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

export const statDays = (from: string, to: string, domain?: string) => get<StatDays>(`api/v1/stats${query({ from, to, domain })}`)
export const statMinutes = (from: string, to: string) => get<StatMinutes>(`api/v1/stats/minutes${query({ from, to })}`)
export const statDomains = (from: string, to: string) => get<StatDomains>(`api/v1/stats/domains${query({ from, to })}`)

// The mail programs that accounts logged in with, and how they connected. An
// account counts once in each row it used in that time, so an account with
// two programs is in both. A field that is "" was not known.
export interface ClientRow {
  accounts: number
  logins: number
  protocol?: string
  program?: string
  version?: string
  os?: string
  osVersion?: string
  security?: string
  tlsVersion?: string
  ipVersion?: string
}

export interface Clients {
  from: string
  to: string
  domain: string | null
  accounts: number
  logins: number
  programs: ClientRow[]
  versions: ClientRow[]
  systems: ClientRow[]
  systemVersions: ClientRow[]
  protocols: ClientRow[]
  security: ClientRow[]
  tlsVersions: ClientRow[]
  ipVersions: ClientRow[]
}

export interface AccountClient {
  protocol: string
  program: string
  version: string
  os: string
  osVersion: string
  security: string
  tlsVersion: string
  ipVersion: number
  firstDay: string
  lastDay: string
  logins: number
}

export const clients = (from: string, to: string, domain?: string) => get<Clients>(`api/v1/clients${query({ from, to, domain })}`)
export const accountClients = (address: string, from: string, to: string) =>
  get<{ address: string; from: string; to: string; clients: AccountClient[] }>(`api/v1/accounts/${encodeURIComponent(address)}/clients${query({ from, to })}`)

// The mail that was refused or went to Junk as spam, per reason ("refused
// blocklist zen.spamhaus.org", "junk filter"), per day, and the servers,
// sender domains and domains here it came from or was for most.
export interface BlockedCount {
  value: string
  count: number
  reasons: string[]
}

export interface Blocked {
  from: string
  to: string
  domain: string | null
  ip: string | null
  sender: string | null
  total: number
  reasons: BlockedCount[]
  servers: BlockedCount[]
  senders: BlockedCount[]
  domains: BlockedCount[]
  days: { day: string; counts: Counts }[]
}

export const blocked = (from: string, to: string, filter: { domain?: string; ip?: string; sender?: string }) =>
  get<Blocked>(`api/v1/blocked${query({ from, to, ...filter })}`)

// The spam history: what smtp-in judged of each message that came in, the
// newest first, kept for some days (MISIV_SPAM_HISTORY_DAYS). A server refused
// for a blocklist before a message came is in it too, without a subject.
export type Outcome = 'inbox' | 'junk' | 'refused' | 'deferred'

export interface HistoryRecipient {
  address: string
  outcome: Outcome | 'forwarded'
  score: number | null // how sure the own filter was that it is spam
}

export interface HistoryEntry {
  id: number
  at: string
  logId: string | null
  ip: string
  helo: string
  host: string | null
  tls: string | null
  mailFrom: string
  author: string | null
  authorName: string | null
  subject: string | null
  messageId: string | null
  size: number
  spf: string | null
  dkim: string[]
  dmarc: string | null
  arc: string | null
  outcome: Outcome
  reasons: string[]
  filter: string | null
  young: string | null
  forwarded: string[]
  milliseconds: number
  to: HistoryRecipient[]
}

export interface HistoryFilter {
  domain?: string
  ip?: string
  sender?: string
  outcome?: Outcome
  q?: string
}

export interface History {
  counts: Record<Outcome, number>
  entries: HistoryEntry[]
  next: number | null
}

// The same messages per outcome in each step (seconds) from from, for a chart.
export interface Throughput {
  from: string
  to: string
  step: number
  outcomes: Record<Outcome, number[]>
}

export const spamThroughput = (filter: Omit<HistoryFilter, 'outcome'>, from: string, to: string, step: number) =>
  get<Throughput>(`api/v1/spam/throughput${query({ ...filter, from, to, step: String(step) })}`)

// How many of those messages had each outcome in a time, and the servers,
// sender domains and domains here with the most. A domain counts its
// recipients, so it can have forwarded too.
export interface StatusTop {
  value: string
  host?: string
  total: number
  counts: Partial<Record<Outcome | 'forwarded', number>>
}

export interface SpamStatus {
  from: string
  to: string
  counts: Record<Outcome, number>
  servers: StatusTop[]
  senders: StatusTop[]
  domains: StatusTop[]
}

export const spamStatus = (filter: Omit<HistoryFilter, 'outcome'>, from: string, to: string) =>
  get<SpamStatus>(`api/v1/spam/status${query({ ...filter, from, to })}`)

export const spamHistory = (filter: HistoryFilter, before?: number) =>
  get<History>(`api/v1/spam/history${query({ ...filter, before: before ? String(before) : undefined })}`)

// A scan: what smtp-in would make of a message as it came in, from the server
// ip that said helo, with the envelope sender from, to the recipient here to.
// Nothing is delivered or noted. Without ip there is no SPF and no blocklist.
export interface ScanRequest {
  ip?: string
  helo?: string
  from?: string
  to?: string
}

export interface ScanResult {
  outcome: Outcome
  reasons: string[]
  answer: string | null // what smtp-in would answer when it refuses or defers
  author: string | null
  spf: { result: string; domain: string | null; helo: boolean; reason: string | null }
  dkim: { domain: string; result: string; reason: string | null }[]
  dmarc: { result: string; domain: string | null; forwarded: boolean }
  arc: { result: string; reason: string | null }
  host?: string | null // the name of the server in DNS, or unknown; not from an older server
  servers: { list: string; reason: string | null; refuse: boolean }[]
  young: string | null // the youngest domain of the sender and the author, with its age
  filter: string | null // what the other filter said
  // The filter of everybody: its score when it learned enough, the score
  // from which it is spam, and how many messages of each it learned from.
  shared: { judged: boolean; score: number | null; limit: number; spam: number; ham: number }
  own: number | null // the score the account of to goes by
}

export const spamScan = (message: Blob | string, r: ScanRequest) =>
  call<ScanResult>('POST', `api/v1/spam/scan${query({ ...r })}`, message, 'message/rfc822')

// The settings for spam as the server goes by them now (they are changed in
// its settings file), and what the filters learned.
export interface SpamCounts {
  spam: number
  ham: number
}

export interface SpamSettings {
  blocklists: string[] // a server on one is refused
  junkBlocklists: string[] // its mail goes to Junk
  domainBlocklists: string[] // mail with a domain on one goes to Junk
  filter: string | null // the other filter, without its password
  clamd: string | null
  attachments: 'refuse' | 'junk' | 'accept'
  newDomainDays: number
  youngDomainDays: number
  historyDays: number
  recipientsPerHour: number
  maxMessageBytes: number
  trustedArcSealers: string[]
  trustedNetworks: string[]
  scores: { spam: number; sure: number; young: number }
  own: { needs: SpamCounts; accounts: number; taught: number; judging: number }
  shared: { needs: SpamCounts; learned: SpamCounts; judges: boolean; sharing: number; most: number }
}

export const spamSettings = () => get<SpamSettings>('api/v1/spam/settings')

// The filter of everybody learns that a message is spam, or that it is not.
// learned is false when it knew that already.
export const spamLearn = (message: Blob | string, spam: boolean) =>
  call<{ spam: boolean; learned: boolean }>('POST', `api/v1/spam/learn${query({ spam: String(spam) })}`, message, 'message/rfc822')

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

export const queue = (after?: string) => get<{ messages: Waiting[]; next: string | null }>(`api/v1/queue${query({ after })}`)
export const queueTotals = () => get<QueueTotals>('api/v1/queue/totals')
export const retryWaiting = (id: number) => call<unknown>('POST', `api/v1/queue/${id}/retry`)
export const removeWaiting = (id: number) => call<void>('DELETE', `api/v1/queue/${id}`)

export const failed = () => get<{ messages: Failed[] }>('api/v1/queue/failed')
export const retryFailed = (name: string) => call<unknown>('POST', `api/v1/queue/failed/${encodeURIComponent(name)}/retry`)
export const removeFailed = (name: string) => call<void>('DELETE', `api/v1/queue/failed/${encodeURIComponent(name)}`)

// LessorMQ, through misiv-admin, with a key of the tenant of Misiv server.
export type Period = '1h' | '6h' | '24h' | '7d'

export interface Durations {
  avg: number
  p50: number
  p95: number
  max: number
}

export interface Figures {
  published: number
  completed: number
  dead_lettered: number
  wait_seconds: Durations | null
  run_seconds: Durations | null
}

export interface History {
  queue: string | null
  period: Period
  bucket_seconds: number
  from: string
  to: string
  totals: Figures
  buckets: (Figures & { at: string })[]
}

export interface LessorQueue {
  name: string
  paused_at: string | null
  settings: { paused: boolean; max_attempts: number; lease_seconds: number }
  stats: {
    ready: number
    delayed: number
    processing: number
    completed: number
    failed: number
    oldest_ready_seconds: number
    oldest_processing_seconds: number
    workers: number
  }
}

export interface LessorWorker {
  consumer: string
  last_claim_at: string | null
  waiting: boolean
  processing: number
  client: string | null
  address: string | null
  active: boolean
}

export interface LessorError {
  type: string
  message: string
  at: string
  attempt: number
  permanent: boolean
  expired?: boolean
  route?: string | null
  consumer?: string | null
}

export interface LessorMessage {
  id: string
  queue: string
  status: 'pending' | 'processing' | 'completed' | 'failed'
  body: unknown
  attempts: number
  max_attempts: number
  available_at: string
  created_at: string
  failed_at: string | null
  completed_at: string | null
  last_error: LessorError | null
}

const L = 'api/lessormq/v1'
const q = encodeURIComponent

export const lessorQueues = () => get<{ items: LessorQueue[] }>(`${L}/queues`)
export const lessorHistory = (period: Period, queue?: string) => get<History>(queue ? `${L}/queues/${q(queue)}/history?period=${period}` : `${L}/history?period=${period}`)
export const lessorWorkers = (queue: string) => get<{ items: LessorWorker[] }>(`${L}/queues/${q(queue)}/workers`)
export const lessorMessages = (queue: string, status: LessorMessage['status'], cursor?: string) =>
  get<{ items: LessorMessage[]; next_cursor: string | null }>(`${L}/queues/${q(queue)}/messages${query({ status, limit: '50', cursor })}`)
export const lessorPause = (queue: string, paused: boolean) => call<LessorQueue>('PATCH', `${L}/queues/${q(queue)}`, { paused })
export const lessorReplay = (id: string) => call<unknown>('POST', `${L}/messages/${q(id)}/replay`)
export const lessorDelete = (id: string) => call<void>('DELETE', `${L}/messages/${q(id)}`)
export const lessorReplayFailed = (queue: string) => call<{ count: number }>('POST', `${L}/queues/${q(queue)}/replay`, { status: 'failed' })
export const lessorPurgeFailed = (queue: string) => call<{ count: number }>('POST', `${L}/queues/${q(queue)}/purge`, { status: 'failed' })
