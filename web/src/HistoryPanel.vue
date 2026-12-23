<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { ChevronDown, ChevronRight, RefreshCw, X } from '@lucide/vue'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import Segmented from './components/Segmented.vue'
import Notice from './components/Notice.vue'
import TimeChart, { type Series } from './TimeChart.vue'
import PieChart, { type Slice } from './PieChart.vue'
import {
  ApiError,
  spamHistory,
  spamStatus,
  spamThroughput,
  statDomains,
  type HistoryEntry,
  type HistoryFilter,
  type HistoryRecipient,
  type Outcome,
  type SpamStatus,
  type StatusTop,
  type Throughput,
} from './api'
import { bytes, count, day, since, when } from './format'

// Each message that came in over SMTP as the server judged it, the newest
// first: from which server and sender, what SPF, DKIM and DMARC said, and what
// became of it for each recipient, with why. Pick a row for all of it; pick a
// server or a sender to see only theirs.

type Pick = 'all' | Outcome
const OUTCOMES: { key: Outcome; name: string; cls: string; color: string }[] = [
  { key: 'inbox', name: 'Inbox', cls: 'bg-ok-bg text-ok', color: 'var(--series-1)' },
  { key: 'junk', name: 'Junk', cls: 'bg-warn-bg text-warn', color: 'var(--series-2)' },
  { key: 'refused', name: 'Refused', cls: 'bg-bad-bg text-bad', color: 'var(--bad)' },
  { key: 'deferred', name: 'Deferred', cls: 'bg-muted text-muted-foreground', color: 'var(--warn)' },
]

// The throughput: the same messages per outcome over the last hour (every
// minute), 24 hours (every 10 minutes) or 7 days (every hour). Not more: the
// history is kept a few days.
type Span = 'hour' | 'day' | 'week'
const SPANS = [
  { value: 'hour', label: 'Hour' },
  { value: 'day', label: '24 hours' },
  { value: 'week', label: '7 days' },
] as const
const SPAN: Record<Span, { seconds: number; step: number; per: string }> = {
  hour: { seconds: 3600, step: 60, per: 'per minute' },
  day: { seconds: 86400, step: 600, per: 'per 10 minutes' },
  week: { seconds: 7 * 86400, step: 3600, per: 'per hour' },
}
const RECIPIENT: Record<HistoryRecipient['outcome'], { name: string; cls: string }> = {
  inbox: { name: 'Inbox', cls: 'text-ok' },
  junk: { name: 'Junk', cls: 'text-warn' },
  forwarded: { name: 'Forwarded', cls: 'text-foreground' },
  refused: { name: 'Refused', cls: 'text-bad' },
  deferred: { name: 'Deferred', cls: 'text-muted-foreground' },
}
const outcomeOf = (o: Outcome) => OUTCOMES.find((x) => x.key === o) ?? OUTCOMES[3]

const domain = ref('')
const ip = ref('')
const sender = ref('')
const outcome = ref<Pick>('all')
const q = ref('')
const typed = ref('')
const entries = ref<HistoryEntry[]>([])
const counts = ref<Record<Outcome, number> | null>(null)
const next = ref<number | null>(null)
const domainNames = ref<string[]>([])
const open = ref(new Set<number>())
const error = ref('')
const loading = ref(false)
const live = ref(false)
const span = ref<Span>('day')
const throughput = ref<Throughput | null>(null)
const status = ref<SpamStatus | null>(null)
// Why the chart and the status are not there: a server without them, or an error.
const chartError = ref('')

const filter = computed<HistoryFilter>(() => ({
  domain: domain.value || undefined,
  ip: ip.value || undefined,
  sender: sender.value || undefined,
  outcome: outcome.value === 'all' ? undefined : outcome.value,
  q: q.value || undefined,
}))

let seq = 0
async function load() {
  const mine = ++seq
  loading.value = true
  chart()
  try {
    const res = await spamHistory(filter.value)
    if (mine !== seq) return
    entries.value = res.entries
    counts.value = res.counts
    next.value = res.next
    error.value = ''
  } catch (e) {
    if (mine === seq) error.value = (e as Error).message
  } finally {
    if (mine === seq) loading.value = false
  }
}

async function more() {
  if (!next.value) return
  const mine = ++seq
  loading.value = true
  try {
    const res = await spamHistory(filter.value, next.value)
    if (mine !== seq) return
    entries.value = [...entries.value, ...res.entries]
    next.value = res.next
  } catch (e) {
    if (mine === seq) error.value = (e as Error).message
  } finally {
    if (mine === seq) loading.value = false
  }
}

let chartSeq = 0
async function chart() {
  const mine = ++chartSeq
  const { seconds, step } = SPAN[span.value]
  const to = new Date()
  const from = new Date(to.getTime() - seconds * 1000)
  const { outcome: _, ...rest } = filter.value
  const iso = (d: Date) => d.toISOString().slice(0, 19) + 'Z'
  try {
    const [t, s] = await Promise.all([spamThroughput(rest, iso(from), iso(to), step), spamStatus(rest, iso(from), iso(to))])
    if (mine !== chartSeq) return
    throughput.value = t
    status.value = s
    chartError.value = ''
  } catch (e) {
    if (mine !== chartSeq) return
    throughput.value = status.value = null
    chartError.value =
      e instanceof ApiError && e.status === 404 ? 'This Misiv server has no throughput and status yet: they come with a newer version.' : (e as Error).message
  }
}
watch(span, chart)

const chartTimes = computed(() => {
  const t = throughput.value
  if (!t) return []
  const start = Date.parse(t.from) / 1000
  return t.outcomes.inbox.map((_, i) => start + i * t.step)
})
const chartSeries = computed<Series[]>(() =>
  OUTCOMES.map((o) => ({ name: o.name, color: o.color, values: throughput.value?.outcomes[o.key] ?? [] })),
)

const slices = computed<Slice[]>(() => OUTCOMES.map((o) => ({ name: o.name, value: status.value?.counts[o.key] ?? 0, color: o.color })))
const spanTotal = computed(() => (status.value ? Object.values(status.value.counts).reduce((a, b) => a + b, 0) : 0))

// The tops: pick one to see only its mail. A domain counts its recipients;
// only a domain here can be picked, as the history has no others.
const BAR: Record<string, string> = { inbox: 'var(--series-1)', forwarded: 'var(--series-3)', junk: 'var(--series-2)', refused: 'var(--bad)', deferred: 'var(--warn)' }
const ORDER = ['inbox', 'forwarded', 'junk', 'refused', 'deferred'] as const
const tops = computed(() => [
  { title: 'Servers', rows: status.value?.servers ?? [], pick: (t: StatusTop) => (ip.value = t.value), can: () => true },
  { title: 'Sender domains', rows: status.value?.senders ?? [], pick: (t: StatusTop) => (sender.value = t.value), can: (t: StatusTop) => t.value !== '' },
  {
    title: 'Domains here',
    rows: status.value?.domains ?? [],
    pick: (t: StatusTop) => (domain.value = t.value),
    can: (t: StatusTop) => domainNames.value.includes(t.value),
  },
])
const most = (rows: StatusTop[]) => Math.max(1, ...rows.map((r) => r.total))
const parts = (t: StatusTop) =>
  ORDER.filter((o) => t.counts[o]).map((o) => ({ key: o, n: t.counts[o] ?? 0, color: BAR[o] }))
const partsText = (t: StatusTop) => parts(t).map((p) => `${p.key} ${count(p.n)}`).join(', ')

// The domains for the choice: those with mail in the last week.
async function names() {
  try {
    const today = new Date()
    const from = new Date(today.getTime() - 6 * 86400_000)
    domainNames.value = (await statDomains(day(from), day(today))).domains.map((d) => d.domain).sort()
  } catch {
    // Without them the choice has only all domains.
  }
}

watch(filter, load)
onMounted(() => {
  load()
  names()
})

// Live: the newest page again every 15 seconds, also after More.
let timer: ReturnType<typeof setInterval> | undefined
watch(live, (on) => {
  clearInterval(timer)
  timer = on ? setInterval(load, 15_000) : undefined
  if (on) load()
})
onUnmounted(() => clearInterval(timer))

// An IP address goes to the server; any other text is looked for in the
// subject, the sender, From and the Message-ID.
function find() {
  const t = typed.value.trim()
  if (/^[0-9a-f:.]+$/i.test(t) && (t.includes(':') || /^\d+(\.\d+){3}$/.test(t))) {
    ip.value = t.toLowerCase()
    q.value = ''
  } else {
    q.value = t
  }
  typed.value = ''
}

function toggle(id: number) {
  const s = new Set(open.value)
  if (!s.delete(id)) s.add(id)
  open.value = s
}

const pickServer = (e: HistoryEntry) => (ip.value = e.ip)
const pickSender = (e: HistoryEntry) => (sender.value = senderDomain(e))
const senderDomain = (e: HistoryEntry) => e.mailFrom.slice(e.mailFrom.lastIndexOf('@') + 1).toLowerCase()

const total = computed(() => (counts.value ? Object.values(counts.value).reduce((a, b) => a + b, 0) : 0))
const choices = computed(() => [
  { value: 'all' as Pick, label: 'All', count: counts.value ? total.value : undefined },
  ...OUTCOMES.map((o) => ({ value: o.key as Pick, label: o.name, count: counts.value?.[o.key] })),
])
const filtered = computed(() => [
  ...(ip.value ? [{ label: `Server ${ip.value}`, clear: () => (ip.value = '') }] : []),
  ...(sender.value ? [{ label: `Sender ${sender.value}`, clear: () => (sender.value = '') }] : []),
  ...(q.value ? [{ label: `“${q.value}”`, clear: () => (q.value = '') }] : []),
])

// The highest score of the own filters of the recipients, or null.
function scoreOf(e: HistoryEntry): number | null {
  const s = e.to.map((t) => t.score).filter((x): x is number => x !== null)
  return s.length ? Math.max(...s) : null
}
const score = (s: number | null) => (s === null ? '–' : s.toFixed(3))

// SPF, DKIM and DMARC as a word and a colour: text too, never colour alone.
function check(result: string | null): string {
  if (result === 'pass') return 'text-ok'
  if (result === 'fail' || result === 'softfail' || result === 'permerror') return 'text-bad'
  return 'text-muted-foreground'
}
function dkim(e: HistoryEntry): string | null {
  if (!e.dkim.length) return null
  const results = e.dkim.map((d) => d.split(' ')[0].split('=').pop() ?? '')
  return results.includes('pass') ? 'pass' : results[0]
}

// How a reason reads.
function why(reason: string): string {
  if (reason === 'DMARC') return 'DMARC of the sender asks for quarantine'
  if (reason === 'filter') return 'the other spam filter'
  if (reason === 'own filter') return 'the own filter of a recipient'
  if (reason.startsWith('blocklist ')) {
    const [, list, has, name] = reason.split(' ')
    return has === 'has' ? `${name} is on ${list}` : `the server is on ${list}`
  }
  if (reason.startsWith('new domain ')) return `newly registered: ${reason.slice(11)}`
  return reason
}
const reasons = (e: HistoryEntry) => e.reasons.map(why).join('; ')

function from(e: HistoryEntry): string {
  if (e.authorName && e.author) return `${e.authorName} <${e.author}>`
  return e.author ?? (e.mailFrom || '(bounce)')
}
const recipients = (e: HistoryEntry) => (e.to.length ? e.to[0].address + (e.to.length > 1 ? ` +${e.to.length - 1}` : '') : '–')
const took = (ms: number) => (ms < 1000 ? `${ms} ms` : `${(ms / 1000).toFixed(1)} s`)
</script>

<template>
  <div class="grid gap-6">
    <div class="flex flex-wrap items-center gap-3">
      <Segmented v-model="outcome" :options="choices" aria-label="Outcome" />
      <NativeSelect v-model="domain" size="sm" aria-label="Domain" class="w-56">
        <NativeSelectOption value="">All domains</NativeSelectOption>
        <NativeSelectOption v-for="d in domainNames" :key="d" :value="d">{{ d }}</NativeSelectOption>
      </NativeSelect>
      <form class="flex gap-2" @submit.prevent="find">
        <Input v-model="typed" class="h-8 w-72" placeholder="Subject, sender, From, Message-ID or IP" aria-label="Find" />
        <Button type="submit" size="sm" variant="outline">Find</Button>
      </form>
      <Button v-for="f in filtered" :key="f.label" size="sm" variant="secondary" :title="`Show all, not only ${f.label}`" @click="f.clear">
        {{ f.label }} <X aria-hidden="true" />
      </Button>
      <div class="ml-auto flex items-center gap-2">
        <span v-if="loading" class="text-xs text-muted-foreground" aria-live="polite">Loading…</span>
        <Button size="sm" :variant="live ? 'default' : 'outline'" :aria-pressed="live" title="The newest again every 15 seconds" @click="live = !live">Live</Button>
        <Button size="sm" variant="outline" @click="load"><RefreshCw aria-hidden="true" />Refresh</Button>
      </div>
    </div>

    <Notice v-if="error" kind="bad" title="The history did not come">{{ error }}</Notice>

    <div v-if="counts" class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
      <button
        v-for="o in OUTCOMES"
        :key="o.key"
        type="button"
        class="rounded-lg border bg-card p-3 text-left hover:border-ring"
        :class="outcome === o.key ? 'border-ring' : ''"
        :aria-pressed="outcome === o.key"
        @click="outcome = outcome === o.key ? 'all' : o.key"
      >
        <div class="text-xs text-muted-foreground">{{ o.name }}</div>
        <div class="text-2xl font-semibold tabular-nums">{{ count(counts[o.key]) }}</div>
        <div class="text-xs text-muted-foreground tabular-nums">{{ total ? Math.round((counts[o.key] / total) * 100) : 0 }}% of {{ count(total) }}</div>
      </button>
    </div>

    <Card>
      <CardHeader class="flex flex-wrap items-start justify-between gap-3">
        <div class="grid gap-1.5">
          <CardTitle>Throughput</CardTitle>
          <CardDescription>The same messages per outcome, {{ SPAN[span].per }}. A server refused for a blocklist counts once for each attempt.</CardDescription>
        </div>
        <Segmented v-model="span" :options="[...SPANS]" aria-label="Time" />
      </CardHeader>
      <CardContent>
        <p v-if="chartError" class="text-sm text-muted-foreground">{{ chartError }}</p>
        <TimeChart v-else-if="chartTimes.length" :label="`Messages ${SPAN[span].per}`" :times="chartTimes" :series="chartSeries" stacked />
      </CardContent>
    </Card>

    <Card v-if="status">
      <CardHeader>
        <CardTitle>Status</CardTitle>
        <CardDescription>
          The same {{ SPAN[span].seconds === 3600 ? 'hour' : SPAN[span].seconds === 86400 ? '24 hours' : '7 days' }}: what became of the messages, and the
          servers, sender domains and domains here with the most. Pick one to see only its mail.
        </CardDescription>
      </CardHeader>
      <CardContent class="grid gap-8 lg:grid-cols-2 2xl:grid-cols-4">
        <div class="min-w-0">
          <h4 class="mb-2 text-sm font-medium">Outcome</h4>
          <p v-if="!spanTotal" class="text-sm text-muted-foreground">No messages in this time.</p>
          <PieChart v-else label="Outcome" :slices="slices" />
        </div>
        <div v-for="l in tops" :key="l.title" class="min-w-0">
          <h4 class="mb-2 text-sm font-medium">{{ l.title }}</h4>
          <p v-if="!l.rows.length" class="text-sm text-muted-foreground">None in this time.</p>
          <ul v-else class="grid gap-1.5 text-sm">
            <li v-for="t in l.rows.slice(0, 10)" :key="t.value" class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3">
              <div class="min-w-0">
                <div class="truncate" :title="[t.value || '(bounce)', t.host].filter(Boolean).join(' ')">
                  <button v-if="l.can(t)" type="button" class="font-mono text-xs hover:underline" @click="l.pick(t)">{{ t.value || '(bounce)' }}</button>
                  <span v-else class="font-mono text-xs">{{ t.value || '(bounce)' }}</span>
                  <span v-if="t.host && t.host !== 'unknown'" class="ml-1 text-xs text-muted-foreground">{{ t.host }}</span>
                </div>
                <div class="mt-0.5 flex h-1.5 gap-px overflow-hidden rounded-full bg-muted" :style="{ width: `${Math.max(2, (t.total / most(l.rows)) * 100)}%` }" :title="partsText(t)">
                  <div v-for="p in parts(t)" :key="p.key" class="h-1.5" :style="{ flexGrow: p.n, background: p.color }" />
                </div>
              </div>
              <span class="text-right font-semibold tabular-nums" :title="partsText(t)">{{ count(t.total) }}</span>
            </li>
          </ul>
        </div>
      </CardContent>
    </Card>

    <Card>
      <CardHeader>
        <CardTitle>History</CardTitle>
        <CardDescription>
          Every message that came in over SMTP, and the servers that were refused for a blocklist before a message came. It has
          addresses and subjects, so the server keeps it only a few days (MISIV_SPAM_HISTORY_DAYS, 7 by default).
        </CardDescription>
      </CardHeader>
      <CardContent class="grid gap-3">
        <p v-if="!entries.length && !loading" class="text-sm text-muted-foreground">No messages.</p>
        <Table v-else>
          <TableHeader>
            <TableRow>
              <TableHead>When</TableHead>
              <TableHead>Outcome</TableHead>
              <TableHead>From</TableHead>
              <TableHead>To</TableHead>
              <TableHead>Subject</TableHead>
              <TableHead>Server</TableHead>
              <TableHead>SPF · DKIM · DMARC</TableHead>
              <TableHead class="text-right">Score</TableHead>
              <TableHead>Why</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <template v-for="e in entries" :key="e.id">
              <TableRow class="cursor-pointer" @click="toggle(e.id)">
                <TableCell class="whitespace-nowrap">
                  <button
                    type="button"
                    class="inline-flex items-center gap-1 text-left"
                    :aria-expanded="open.has(e.id)"
                    :aria-label="`All of the message of ${when(e.at)}`"
                    @click.stop="toggle(e.id)"
                  >
                    <ChevronDown v-if="open.has(e.id)" class="size-3.5" aria-hidden="true" />
                    <ChevronRight v-else class="size-3.5" aria-hidden="true" />
                    <span :title="when(e.at)">{{ since(e.at) }}</span>
                  </button>
                </TableCell>
                <TableCell>
                  <span class="rounded px-1.5 py-0.5 text-xs font-medium" :class="outcomeOf(e.outcome).cls">{{ outcomeOf(e.outcome).name }}</span>
                </TableCell>
                <TableCell class="max-w-64">
                  <div class="truncate" :title="from(e)">{{ e.authorName || e.author || e.mailFrom || '(bounce)' }}</div>
                  <div v-if="e.author && e.authorName" class="truncate font-mono text-xs text-muted-foreground">{{ e.author }}</div>
                </TableCell>
                <TableCell class="max-w-52 truncate font-mono text-xs" :title="e.to.map((t) => t.address).join(', ')">{{ recipients(e) }}</TableCell>
                <TableCell class="max-w-72">
                  <div v-if="e.subject" class="truncate" :title="e.subject">{{ e.subject }}</div>
                  <div v-else class="text-xs text-muted-foreground">{{ e.logId ? '(no subject)' : '(no message came)' }}</div>
                </TableCell>
                <TableCell class="max-w-48">
                  <div class="font-mono text-xs">{{ e.ip }}</div>
                  <div v-if="e.host && e.host !== 'unknown'" class="truncate text-xs text-muted-foreground" :title="e.host">{{ e.host }}</div>
                </TableCell>
                <TableCell class="whitespace-nowrap text-xs">
                  <template v-if="e.spf || e.dmarc || e.dkim.length">
                    <span :class="check(e.spf)">{{ e.spf ?? '–' }}</span> · <span :class="check(dkim(e))">{{ dkim(e) ?? '–' }}</span> ·
                    <span :class="check(e.dmarc)">{{ e.dmarc ?? '–' }}</span>
                  </template>
                  <span v-else class="text-muted-foreground">–</span>
                </TableCell>
                <TableCell class="text-right tabular-nums" :class="(scoreOf(e) ?? 0) >= 0.8 ? 'text-warn' : ''">{{ score(scoreOf(e)) }}</TableCell>
                <TableCell class="max-w-72 truncate text-xs text-muted-foreground" :title="reasons(e)">{{ reasons(e) || '–' }}</TableCell>
              </TableRow>
              <TableRow v-if="open.has(e.id)" class="bg-muted/40 hover:bg-muted/40">
                <TableCell colspan="9" class="whitespace-normal">
                  <div class="grid gap-6 py-2 lg:grid-cols-3">
                    <dl class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-sm">
                      <dt class="text-muted-foreground">Received</dt>
                      <dd>{{ when(e.at) }}</dd>
                      <dt class="text-muted-foreground">Server</dt>
                      <dd class="break-all">
                        <span class="font-mono text-xs">{{ e.ip }}</span>
                        <span v-if="e.host" class="text-muted-foreground"> {{ e.host === 'unknown' ? '(no name in DNS)' : e.host }}</span>
                      </dd>
                      <dt class="text-muted-foreground">HELO</dt>
                      <dd class="break-all font-mono text-xs">{{ e.helo || '–' }}</dd>
                      <dt class="text-muted-foreground">Encryption</dt>
                      <dd>{{ e.tls ?? 'none' }}</dd>
                      <dt class="text-muted-foreground">Sender</dt>
                      <dd class="break-all font-mono text-xs">{{ e.mailFrom || '(bounce)' }}</dd>
                      <dt class="text-muted-foreground">From</dt>
                      <dd class="break-all">{{ e.author ? from(e) : '–' }}</dd>
                      <dt class="text-muted-foreground">Subject</dt>
                      <dd class="break-words">{{ e.subject ?? '–' }}</dd>
                      <dt class="text-muted-foreground">Message-ID</dt>
                      <dd class="break-all font-mono text-xs">{{ e.messageId ?? '–' }}</dd>
                      <dt class="text-muted-foreground">Size</dt>
                      <dd>{{ e.logId ? bytes(e.size) : '–' }}</dd>
                      <dt class="text-muted-foreground">Log id</dt>
                      <dd class="font-mono text-xs">{{ e.logId ?? '–' }}</dd>
                    </dl>
                    <dl class="grid grid-cols-[auto_minmax(0,1fr)] content-start gap-x-4 gap-y-1 text-sm">
                      <dt class="text-muted-foreground">Outcome</dt>
                      <dd>
                        <span class="rounded px-1.5 py-0.5 text-xs font-medium" :class="outcomeOf(e.outcome).cls">{{ outcomeOf(e.outcome).name }}</span>
                        <span v-if="e.logId" class="ml-2 text-xs text-muted-foreground">in {{ took(e.milliseconds) }}</span>
                      </dd>
                      <dt class="text-muted-foreground">Why</dt>
                      <dd>
                        <ul v-if="e.reasons.length" class="grid gap-0.5">
                          <li v-for="r in e.reasons" :key="r" class="break-words">{{ why(r) }}</li>
                        </ul>
                        <span v-else class="text-muted-foreground">nothing against it</span>
                      </dd>
                      <dt class="text-muted-foreground">SPF</dt>
                      <dd :class="check(e.spf)">{{ e.spf ?? '–' }}</dd>
                      <dt class="text-muted-foreground">DKIM</dt>
                      <dd>
                        <div v-for="d in e.dkim" :key="d" class="break-all font-mono text-xs" :class="check(d.split(' ')[0].split('=').pop() ?? '')">{{ d }}</div>
                        <span v-if="!e.dkim.length" class="text-muted-foreground">no signature</span>
                      </dd>
                      <dt class="text-muted-foreground">DMARC</dt>
                      <dd :class="check(e.dmarc)">{{ e.dmarc ?? '–' }}</dd>
                      <dt class="text-muted-foreground">ARC</dt>
                      <dd :class="check(e.arc)">{{ e.arc ?? '–' }}</dd>
                      <template v-if="e.filter">
                        <dt class="text-muted-foreground">Other filter</dt>
                        <dd class="break-words">{{ e.filter }}</dd>
                      </template>
                      <template v-if="e.young">
                        <dt class="text-muted-foreground">Young domain</dt>
                        <dd>{{ e.young }}</dd>
                      </template>
                    </dl>
                    <div class="grid content-start gap-3 text-sm">
                      <table class="w-full">
                        <thead>
                          <tr class="text-left text-xs text-muted-foreground">
                            <th class="pb-1 font-normal">Recipient</th>
                            <th class="pb-1 font-normal">Outcome</th>
                            <th class="pb-1 text-right font-normal">Score</th>
                          </tr>
                        </thead>
                        <tbody>
                          <tr v-for="t in e.to" :key="t.address">
                            <td class="break-all py-0.5 pr-3 font-mono text-xs">{{ t.address }}</td>
                            <td class="py-0.5 pr-3" :class="RECIPIENT[t.outcome]?.cls">{{ RECIPIENT[t.outcome]?.name ?? t.outcome }}</td>
                            <td class="py-0.5 text-right tabular-nums">{{ score(t.score) }}</td>
                          </tr>
                        </tbody>
                      </table>
                      <div v-if="e.forwarded.length">
                        <div class="text-xs text-muted-foreground">Forwarded</div>
                        <div v-for="f in e.forwarded" :key="f" class="break-all font-mono text-xs">{{ f }}</div>
                      </div>
                      <div class="flex flex-wrap gap-2">
                        <Button size="sm" variant="outline" @click.stop="pickServer(e)">Only server {{ e.ip }}</Button>
                        <Button v-if="e.mailFrom" size="sm" variant="outline" @click.stop="pickSender(e)">Only sender {{ senderDomain(e) }}</Button>
                      </div>
                    </div>
                  </div>
                </TableCell>
              </TableRow>
            </template>
          </TableBody>
        </Table>
        <Button v-if="next" variant="outline" size="sm" class="w-fit" :disabled="loading" @click="more">More</Button>
      </CardContent>
    </Card>
  </div>
</template>
