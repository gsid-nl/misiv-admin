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
