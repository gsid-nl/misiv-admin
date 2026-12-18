<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import Segmented from './components/Segmented.vue'
import Notice from './components/Notice.vue'
import TimeChart, { type Series } from './TimeChart.vue'
import CounterPanels from './CounterPanels.vue'
import FigureList from './FigureList.vue'
import PieChart, { type Slice } from './PieChart.vue'
import { failed, queueTotals, statDays, statDomains, statMinutes, type Counts, type StatDomains } from './api'
import { CHECK_RESULTS, checkSeries, describe, isBytes, ordered, panels, sum, type CheckResult } from './counters'
import { bytes, count, day, percent } from './format'

// What the server did: totals over a time, lines over that time, the
// counters by subject (and every one by name in a table), and the
// domains. The last hour and day come per minute for all domains
// together; longer times per day, also per domain.

const emit = defineEmits<{ queue: [] }>()

type Range = 'hour' | 'day' | 'week' | 'month' | 'quarter'
const RANGES = [
  { value: 'hour', label: 'Hour' },
  { value: 'day', label: '24 hours' },
  { value: 'week', label: '7 days' },
  { value: 'month', label: '30 days' },
  { value: 'quarter', label: '90 days' },
] as const
const DAYS: Partial<Record<Range, number>> = { week: 7, month: 30, quarter: 90 }

const range = ref<Range>('day')
const domain = ref('')
const perDay = computed(() => DAYS[range.value] !== undefined)

const times = ref<number[]>([])
const points = ref<Counts[]>([])
const totals = ref<Counts>({})
const domains = ref<StatDomains['domains']>([])
const waiting = ref<number | null>(null)
const failedCount = ref<number | null>(null)
const error = ref('')
const loading = ref(false)

// Minutes come only when something was counted: fill the gaps with nothing,
// in steps of `step` seconds.
function byMinute(list: { minute: string; counts: Counts }[], from: number, to: number, step: number) {
  const start = Math.floor(from / step) * step
  const t: number[] = []
  const p: Counts[] = []
  for (let s = start; s < to; s += step) {
    t.push(s)
    p.push({})
  }
  for (const m of list) {
    const i = Math.floor((Date.parse(m.minute) / 1000 - start) / step)
    if (i < 0 || i >= p.length) continue
    for (const [k, v] of Object.entries(m.counts)) p[i][k] = (p[i][k] ?? 0) + v
  }
  return { t, p }
}

function byDay(list: { day: string; counts: Counts }[], from: Date, n: number) {
  const index = new Map(list.map((d) => [d.day, d.counts]))
  const t: number[] = []
  const p: Counts[] = []
  for (let i = 0; i < n; i++) {
    const d = new Date(from.getTime() + i * 86400_000)
    t.push(d.getTime() / 1000)
    p.push(index.get(day(d)) ?? {})
  }
  return { t, p }
}

function addUp(p: Counts[]): Counts {
  const out: Counts = {}
  for (const c of p) for (const [k, v] of Object.entries(c)) out[k] = (out[k] ?? 0) + v
  return out
}

let seq = 0
async function load() {
  const mine = ++seq
  loading.value = true
  try {
    const now = new Date()
    const days = DAYS[range.value]
    let t: number[]
    let p: Counts[]
    let tot: Counts
    let doms: StatDomains['domains'] = []
    if (days === undefined) {
      const hours = range.value === 'hour' ? 1 : 24
      const to = new Date(Math.ceil(now.getTime() / 60_000) * 60_000)
      const from = new Date(to.getTime() - hours * 3600_000)
      const res = await statMinutes(from.toISOString(), to.toISOString())
      ;({ t, p } = byMinute(res.minutes, from.getTime() / 1000, to.getTime() / 1000, hours === 1 ? 60 : 600))
      tot = addUp(p)
    } else {
      const today = new Date(day(now) + 'T00:00:00Z')
      const from = new Date(today.getTime() - (days - 1) * 86400_000)
      const [res, per] = await Promise.all([statDays(day(from), day(today), domain.value || undefined), statDomains(day(from), day(today))])
      ;({ t, p } = byDay(res.days, from, days))
      tot = res.totals
      doms = per.domains
    }
    const [q, f] = await Promise.allSettled([queueTotals(), failed()])
    if (mine !== seq) return
    times.value = t
    points.value = p
    totals.value = tot
    domains.value = doms
    waiting.value = q.status === 'fulfilled' ? q.value.messages : null
    failedCount.value = f.status === 'fulfilled' ? f.value.messages.length : null
    error.value = ''
  } catch (e) {
    if (mine === seq) error.value = (e as Error).message
  } finally {
    if (mine === seq) loading.value = false
  }
}

watch([range, domain], load)
watch(perDay, (d) => {
  if (!d) domain.value = ''
})

// Fresh figures every minute, while the page is in view.
let timer: number | undefined
onMounted(() => {
  load()
  timer = window.setInterval(() => {
    if (document.visibilityState === 'visible') load()
  }, 60_000)
})
onBeforeUnmount(() => window.clearInterval(timer))

const line = (name: string, color: string, ...counters: string[]): Series => ({ name, color, values: points.value.map((c) => sum(c, ...counters)) })

const charts = computed(() => [
  {
    key: 'in',
    label: 'Mail coming in',
    series: [line('Came in', 'var(--series-1)', 'in.messages'), line('To Junk', 'var(--series-2)', 'in.spam'), line('Refused', 'var(--series-3)', 'in.refused')],
  },
  {
    key: 'delivery',
    label: 'Recipients that got mail',
    series: [
      line('In a mailbox here', 'var(--series-1)', 'delivery.local'),
      line('On another server', 'var(--series-2)', 'delivery.remote', 'delivery.forwarded'),
      line('Try again later', 'var(--series-3)', 'delivery.deferred'),
    ],
  },
  {
    key: 'logins',
    label: 'Logins',
    series: [
      line('Right password', 'var(--series-1)', 'logins.imap', 'logins.submission', 'logins.jmap'),
      line('Wrong password', 'var(--series-2)', 'logins.failed'),
      line('Blocked', 'var(--series-3)', 'logins.blocked'),
    ],
  },
])

// The figures under the charts, from the panels of the counters; the
// panels shown there do not come again further down.
const view = computed(() => panels(totals.value))
const panel = (title: string) => view.value.panels.find((p) => p.title === title)?.rows ?? []
const UNDER_CHARTS = ['Coming in', 'Refused', 'Logins and connections']

const loginSlices = computed<Slice[]>(() => {
  const c = totals.value
  return [
    { name: 'IMAP', value: sum(c, 'logins.imap'), color: 'var(--series-1)', key: 'logins.imap' },
    { name: 'To send (465, 587)', value: sum(c, 'logins.submission'), color: 'var(--series-2)', key: 'logins.submission' },
    { name: 'JMAP', value: sum(c, 'logins.jmap'), color: 'var(--series-3)', key: 'logins.jmap' },
    { name: 'Wrong password', value: sum(c, 'logins.failed'), color: 'var(--bad)', key: 'logins.failed' },
    { name: 'Blocked: tried too often', value: sum(c, 'logins.blocked'), color: 'var(--warn)', key: 'logins.blocked' },
  ]
})
const connections = computed(() =>
  [
    { name: 'IMAP connections', key: 'imap.connections' },
    { name: 'Connections to change Sieve filters', key: 'managesieve.connections' },
  ]
    .map((c) => ({ ...c, value: sum(totals.value, c.key) }))
    .filter((c) => c.value),
)

// What SPF, DKIM, DMARC and ARC said, in stacked bars on one scale.
const CHECK_LOOK: Record<CheckResult, { name: string; color: string }> = {
  pass: { name: 'pass', color: 'var(--ok)' },
  fail: { name: 'fail', color: 'var(--bad)' },
  other: { name: 'other (softfail, neutral, an error)', color: 'var(--warn)' },
  none: { name: 'none', color: 'var(--muted)' },
}
const checks = computed(() =>
  checkSeries(points.value).map((c) => ({
    name: c.name,
    series: CHECK_RESULTS.map((r) => ({ ...CHECK_LOOK[r], values: c.values[r] })),
  })),
)
const checkMax = computed(() => {
  let m = 0
  for (const c of checks.value) for (let i = 0; i < times.value.length; i++) m = Math.max(m, c.series.reduce((a, s) => a + (s.values[i] ?? 0), 0))
  return m
})

const tiles = computed(() => {
  const c = totals.value
  const came = sum(c, 'in.messages')
  return [
    { label: 'Came in', value: count(came), note: `${percent(sum(c, 'in.spam'), came)} to Junk` },
    { label: 'Refused', value: count(sum(c, 'in.refused')), note: `${count(sum(c, 'in.recipient_refused'))} recipients refused` },
    { label: 'Sent by accounts', value: count(sum(c, 'out.messages')), note: `${count(sum(c, 'out.recipients'))} recipients` },
    { label: 'Delivered', value: count(sum(c, 'delivery.local', 'delivery.remote', 'delivery.forwarded')), note: `${count(sum(c, 'delivery.bounced'))} bounced` },
    { label: 'Logins', value: count(sum(c, 'logins.imap', 'logins.submission', 'logins.jmap')), note: `${count(sum(c, 'logins.failed'))} wrong passwords` },
  ]
})

const rows = computed(() => ordered(totals.value).map((name) => ({ name, text: describe(name), value: isBytes(name) ? bytes(totals.value[name]) : count(totals.value[name]) })))

const domainRows = computed(() =>
  [...domains.value]
    .map((d) => ({
      domain: d.domain,
      came: sum(d.counts, 'in.messages'),
      spam: sum(d.counts, 'in.spam'),
      sent: sum(d.counts, 'out.messages'),
      bounced: sum(d.counts, 'delivery.bounced'),
    }))
    .sort((a, b) => b.came + b.sent - (a.came + a.sent) || a.domain.localeCompare(b.domain)),
)
const domainNames = computed(() => domains.value.map((d) => d.domain).sort())
</script>

<template>
  <div class="grid gap-6">
    <div class="flex flex-wrap items-center gap-3">
      <Segmented v-model="range" :options="[...RANGES]" aria-label="Time" />
      <NativeSelect v-if="perDay" v-model="domain" size="sm" aria-label="Domain" class="w-56">
        <NativeSelectOption value="">All domains</NativeSelectOption>
        <NativeSelectOption v-for="d in domainNames" :key="d" :value="d">{{ d }}</NativeSelectOption>
      </NativeSelect>
      <span v-else class="text-xs text-muted-foreground">Per domain: pick 7 days or more.</span>
      <span v-if="loading" class="text-xs text-muted-foreground" aria-live="polite">Loading…</span>
    </div>

    <Notice v-if="error" kind="bad" title="The figures did not come">{{ error }}</Notice>

    <div class="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-6">
      <div v-for="t in tiles" :key="t.label" class="rounded-lg border bg-card p-3">
        <div class="text-xs text-muted-foreground">{{ t.label }}</div>
        <div class="text-2xl font-semibold tabular-nums">{{ t.value }}</div>
        <div class="text-xs text-muted-foreground tabular-nums">{{ t.note }}</div>
      </div>
      <button type="button" class="rounded-lg border bg-card p-3 text-left hover:bg-muted" @click="emit('queue')">
        <div class="text-xs text-muted-foreground">In the queue now</div>
        <div class="text-2xl font-semibold tabular-nums">{{ waiting == null ? '–' : count(waiting) }}</div>
        <div v-if="failedCount" class="text-xs font-medium text-bad">{{ count(failedCount) }} could not be taken in</div>
        <div v-else class="text-xs text-muted-foreground">nothing failed</div>
      </button>
    </div>

    <Card>
      <CardContent class="grid gap-8 lg:grid-cols-2 2xl:grid-cols-3">
        <div v-for="c in charts" :key="c.key" class="grid min-w-0 content-start gap-4">
          <TimeChart :label="c.label" :times="times" :series="c.series" :days="perDay" />
          <div v-if="c.key === 'in' && (panel('Coming in').length || panel('Refused').length)" class="grid gap-4 sm:grid-cols-2">
            <FigureList v-if="panel('Coming in').length" title="Came in" :rows="panel('Coming in')" />
            <FigureList v-if="panel('Refused').length" title="Refused" :rows="panel('Refused')" />
          </div>
          <PieChart v-if="c.key === 'logins' && loginSlices.some((s) => s.value)" label="Logins" :slices="loginSlices">
            <template v-if="connections.length">
              <span class="col-span-4 mt-1 border-t" />
              <template v-for="k in connections" :key="k.key">
                <span />
                <span :title="k.key">{{ k.name }}</span>
                <span class="text-right font-semibold tabular-nums">{{ count(k.value) }}</span>
                <span />
              </template>
            </template>
          </PieChart>
        </div>
      </CardContent>
    </Card>

    <Card v-if="checks.length">
      <CardHeader><CardTitle>Checks of incoming mail</CardTitle></CardHeader>
      <CardContent class="grid gap-3">
        <ul class="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
          <li v-for="r in CHECK_RESULTS" :key="r" class="flex items-center gap-1.5">
            <span class="size-2.5 rounded-sm" :style="{ background: CHECK_LOOK[r].color }" />{{ CHECK_LOOK[r].name }}
          </li>
        </ul>
        <div class="grid gap-6 md:grid-cols-2 2xl:grid-cols-4">
          <TimeChart v-for="c in checks" :key="c.name" :label="c.name" :times="times" :series="c.series" :days="perDay" stacked :max="checkMax" :legend="false" :height="100" />
        </div>
      </CardContent>
    </Card>

    <CounterPanels v-if="rows.length" :totals="totals" :skip="UNDER_CHARTS" />
    <p v-else class="text-sm text-muted-foreground">Nothing was counted in this time.</p>

    <div class="grid items-start gap-6 xl:grid-cols-2">
      <Card>
        <CardHeader><CardTitle>Domains</CardTitle></CardHeader>
        <CardContent>
          <p v-if="!perDay" class="text-sm text-muted-foreground">The figures per domain are kept per day: pick 7 days or more.</p>
          <p v-else-if="!domainRows.length" class="text-sm text-muted-foreground">No domain had mail in this time.</p>
          <Table v-else>
            <TableHeader>
              <TableRow>
                <TableHead>Domain</TableHead>
                <TableHead class="text-right">Came in</TableHead>
                <TableHead class="text-right">To Junk</TableHead>
                <TableHead class="text-right">Sent</TableHead>
                <TableHead class="text-right">Bounced</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="d in domainRows" :key="d.domain" :data-state="d.domain === domain ? 'selected' : undefined">
                <TableCell>
                  <button type="button" class="text-left hover:underline" :title="`Only ${d.domain}`" @click="domain = domain === d.domain ? '' : d.domain">{{ d.domain }}</button>
                </TableCell>
                <TableCell class="text-right tabular-nums">{{ count(d.came) }}</TableCell>
                <TableCell class="text-right tabular-nums">{{ count(d.spam) }}</TableCell>
                <TableCell class="text-right tabular-nums">{{ count(d.sent) }}</TableCell>
                <TableCell class="text-right tabular-nums">{{ count(d.bounced) }}</TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </CardContent>
      </Card>

      <Card v-if="rows.length">
        <details>
          <summary class="cursor-pointer px-6 text-sm font-medium">Every counter by name ({{ rows.length }})</summary>
          <CardContent class="pt-4">
            <Table>
              <TableHeader>
                <TableRow><TableHead>What</TableHead><TableHead class="text-right">Total</TableHead></TableRow>
              </TableHeader>
              <TableBody>
                <TableRow v-for="r in rows" :key="r.name">
                  <TableCell class="whitespace-normal">{{ r.text }} <span class="font-mono text-xs text-muted-foreground">{{ r.name }}</span></TableCell>
                  <TableCell class="text-right tabular-nums">{{ r.value }}</TableCell>
                </TableRow>
              </TableBody>
            </Table>
          </CardContent>
        </details>
      </Card>
    </div>
  </div>
</template>
