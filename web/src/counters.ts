import type { Counts } from './api'

// What each counter of Misiv server means, from docs/admin-api.md there.
// A name with a reason after it (in.refused.dmarc) gets the text of its
// group and the reason.

const NAMES: Record<string, string> = {
  'in.connections': 'Connections of other servers on port 25',
  'in.messages': 'Messages that came in',
  'in.recipients': 'Recipients of messages that came in',
  'in.bytes': 'Size of the messages that came in',
  'in.encrypted': 'Messages that came in over TLS',
  'in.refused': 'Messages refused',
  'in.deferred': 'Messages the sender has to try again later',
  'in.broke_off': 'Connections that broke off before the end',
  'in.recipient_refused': 'Recipients refused',
  'in.spam': 'Messages that went to Junk for everybody',
  'in.ham': 'Messages that did not go to Junk',
  'in.own_spam': "Recipients whose own filter put a message in Junk",
  'in.scanned': 'Messages the other spam filter looked at',
  'in.filter_failed': 'Messages that came in without the other spam filter',
  'in.forwarded': 'Copies that went on to another server',
  'in.spf': 'SPF',
  'in.dkim': 'DKIM',
  'in.dmarc': 'DMARC',
  'in.arc': 'ARC',
  'out.messages': 'Messages that accounts sent',
  'out.recipients': 'Recipients of messages that accounts sent',
  'out.bytes': 'Size of the messages that accounts sent',
  'out.refused': 'Sent messages and recipients refused on port 465 or 587',
  'out.vacation': 'Answers for somebody who is away',
  'delivery.local': 'Delivered into a mailbox here',
  'delivery.remote': 'Delivered to another server',
  'delivery.forwarded': 'Delivered through an address that forwards',
  'delivery.encrypted': 'Delivered to another server over TLS',
  'delivery.plain': 'Delivered to another server without TLS',
  'delivery.deferred': 'Delivery attempts to do again',
  'delivery.bounced': 'Recipients who will not get a message',
  'delivery.expired': 'Recipients the server gave up on after five days',
  'delivery.reports': 'Reports that told a sender about it',
  'logins.imap': 'Logins over IMAP',
  'logins.submission': 'Logins to send (465, 587)',
  'logins.jmap': 'Logins over JMAP',
  'logins.failed': 'Logins with a wrong password',
  'logins.blocked': 'Logins of a network that tried too often',
  'imap.connections': 'Connections over IMAP',
  'managesieve.connections': 'Connections to change Sieve filters',
  'queue.failed': 'Messages the server could not take in',
  'learned.spam': 'Messages put in Junk by people',
  'learned.ham': 'Messages taken out of Junk by people',
}

export function describe(name: string): string {
  if (NAMES[name]) return NAMES[name]
  const dot = name.lastIndexOf('.')
  const group = NAMES[name.slice(0, dot)]
  return group ? `${group}: ${name.slice(dot + 1).replaceAll('_', ' ')}` : name
}

export const isBytes = (name: string) => name.endsWith('.bytes')

export const sum = (c: Counts, ...names: string[]) => names.reduce((a, n) => a + (c[n] ?? 0), 0)

// Counters in a fixed order: by group, the group's own total first.
export function ordered(c: Counts): string[] {
  const groups = ['in', 'out', 'delivery', 'logins', 'imap', 'managesieve', 'queue', 'learned']
  const rank = (n: string) => {
    const g = groups.indexOf(n.split('.')[0])
    return g < 0 ? groups.length : g
  }
  return Object.keys(c).sort((a, b) => rank(a) - rank(b) || a.localeCompare(b))
}

// The counters by subject, for the panels of the overview. A row is a
// counter (or the sum of a few); its parts are rows under it, each with
// its share of that row: the reasons of a counter (in.refused.dmarc) come
// as parts by themselves. A panel shows only the rows that counted
// something. The checks (SPF, DKIM, DMARC, ARC) come apart, over time.

interface RowSpec {
  label: string
  names: string[] // added up
  parts?: RowSpec[]
  reasons?: string // its reasons are name.REASON
  reasonLabels?: Record<string, string>
}

interface PanelSpec {
  title: string
  rows: RowSpec[]
}

export interface PanelRow {
  key: string // the counters, for a title
  label: string
  value: number
  bytes: boolean
  share?: number // of the row above, 0..1
  parts: PanelRow[]
}

export interface Panel {
  title: string
  rows: PanelRow[]
}

const row = (label: string, names: string | string[], more: Partial<RowSpec> = {}): RowSpec => ({
  label,
  names: Array.isArray(names) ? names : [names],
  ...more,
})

const PANELS: PanelSpec[] = [
  {
    title: 'Coming in',
    rows: [
      row('Messages', 'in.messages', {
        parts: [row('Not to Junk', 'in.ham'), row('To Junk for everybody', 'in.spam'), row('Over TLS', 'in.encrypted')],
      }),
      row('Recipients', 'in.recipients'),
      row('Size', 'in.bytes'),
      row('Copies sent on to another server', 'in.forwarded'),
      row('Connections on port 25', 'in.connections', { parts: [row('Broke off before the end', 'in.broke_off')] }),
      row('Could not be taken in', 'queue.failed'),
    ],
  },
  {
    title: 'Refused',
    rows: [
      row('Messages', 'in.refused', { reasons: 'in.refused' }),
      row('Recipients', 'in.recipient_refused', {
        reasons: 'in.recipient_refused',
        reasonLabels: { relay: 'relay: not a domain here', unknown: 'unknown address' },
      }),
      row('To try again later', 'in.deferred', { reasons: 'in.deferred' }),
    ],
  },
  {
    title: 'Junk',
    rows: [
      row('To Junk for everybody', 'in.spam', { reasons: 'in.spam' }),
      row('To Junk by their own filter', 'in.own_spam'),
      row('Looked at by the other spam filter', 'in.scanned'),
      row('Came in without it: no answer', 'in.filter_failed'),
      row('Put in Junk by people', 'learned.spam'),
      row('Taken out of Junk by people', 'learned.ham'),
    ],
  },
  {
    title: 'Sent by accounts',
    rows: [
      row('Messages', 'out.messages', { parts: [row('Answers for somebody who is away', 'out.vacation')] }),
      row('Recipients', 'out.recipients'),
      row('Size', 'out.bytes'),
      row('Not taken on port 465 or 587', 'out.refused', { reasons: 'out.refused', reasonLabels: { too_many: 'too many' } }),
    ],
  },
  {
    title: 'Delivery',
    rows: [
      row('Recipients that got it', ['delivery.local', 'delivery.remote', 'delivery.forwarded'], {
        parts: [
          row('In a mailbox here', 'delivery.local'),
          row('On another server', 'delivery.remote'),
          row('Through an address that forwards', 'delivery.forwarded'),
        ],
      }),
      row('To another server', ['delivery.encrypted', 'delivery.plain'], {
        parts: [row('Over TLS', 'delivery.encrypted'), row('Without TLS', 'delivery.plain')],
      }),
      row('Attempts to do again', 'delivery.deferred'),
      row('Recipients who will not get it', 'delivery.bounced', { parts: [row('Given up after five days', 'delivery.expired')] }),
      row('Reports to the sender', 'delivery.reports'),
    ],
  },
  {
    title: 'Logins and connections',
    rows: [
      row('Logins', ['logins.imap', 'logins.submission', 'logins.jmap'], {
        parts: [row('IMAP', 'logins.imap'), row('To send (465, 587)', 'logins.submission'), row('JMAP', 'logins.jmap')],
      }),
      row('Wrong password', 'logins.failed'),
      row('Blocked: tried too often', 'logins.blocked'),
      row('IMAP connections', 'imap.connections'),
      row('Connections to change Sieve filters', 'managesieve.connections'),
    ],
  },
]

const CHECKS = [
  ['SPF', 'in.spf'],
  ['DKIM', 'in.dkim'],
  ['DMARC', 'in.dmarc'],
  ['ARC', 'in.arc'],
] as const

// What a check said: pass, fail and none, and the rest (softfail,
// neutral, temperror, ...) together.
export const CHECK_RESULTS = ['pass', 'fail', 'other', 'none'] as const
export type CheckResult = (typeof CHECK_RESULTS)[number]

export interface CheckSeries {
  name: string
  total: number
  values: Record<CheckResult, number[]>
}

// checkSeries gives what each check said at each point in time, for the
// checks that said anything.
export function checkSeries(points: Counts[]): CheckSeries[] {
  const out: CheckSeries[] = []
  for (const [name, prefix] of CHECKS) {
    const values: Record<CheckResult, number[]> = { pass: [], fail: [], other: [], none: [] }
    let total = 0
    for (const c of points) {
      const at: Record<CheckResult, number> = { pass: 0, fail: 0, other: 0, none: 0 }
      for (const [k, n] of Object.entries(c)) {
        if (!k.startsWith(prefix + '.') || k.slice(prefix.length + 1).includes('.')) continue
        const r = k.slice(prefix.length + 1)
        at[r === 'pass' || r === 'fail' || r === 'none' ? r : 'other'] += n
        total += n
      }
      for (const r of CHECK_RESULTS) values[r].push(at[r])
    }
    if (total) out.push({ name, total, values })
  }
  return out
}

// The reasons of a counter: the names one level under it.
function reasonsOf(c: Counts, name: string): string[] {
  return Object.keys(c).filter((n) => n.startsWith(name + '.') && !n.slice(name.length + 1).includes('.'))
}

// panels gives the panels for the totals, and the counters that no panel
// and no chart of the checks shows, so that nothing is lost.
export function panels(c: Counts): { panels: Panel[]; other: string[] } {
  const shown = new Set<string>()
  const build = (spec: RowSpec, of?: number): PanelRow | null => {
    const value = sum(c, ...spec.names)
    if (!value) return null
    spec.names.forEach((n) => shown.add(n))
    const parts: PanelRow[] = []
    for (const p of spec.parts ?? []) {
      const r = build(p, value)
      if (r) parts.push(r)
    }
    if (spec.reasons) {
      for (const n of reasonsOf(c, spec.reasons).sort((a, b) => c[b] - c[a] || a.localeCompare(b))) {
        shown.add(n)
        if (!c[n]) continue
        const reason = n.slice(spec.reasons.length + 1)
        parts.push({
          key: n,
          label: spec.reasonLabels?.[reason] ?? reason.replaceAll('_', ' '),
          value: c[n],
          bytes: false,
          share: c[n] / value,
          parts: [],
        })
      }
    }
    return {
      key: spec.names.join(' + '),
      label: spec.label,
      value,
      bytes: spec.names.every(isBytes),
      share: of ? value / of : undefined,
      parts,
    }
  }
  const out: Panel[] = []
  for (const p of PANELS) {
    const rows = p.rows.map((r) => build(r)).filter((r): r is PanelRow => r !== null)
    if (rows.length) out.push({ title: p.title, rows })
  }
  for (const [, prefix] of CHECKS) reasonsOf(c, prefix).forEach((n) => shown.add(n))
  return { panels: out, other: ordered(c).filter((n) => !shown.has(n) && c[n]) }
}
