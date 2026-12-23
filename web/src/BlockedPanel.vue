<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { X } from '@lucide/vue'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import Segmented from './components/Segmented.vue'
import Notice from './components/Notice.vue'
import TimeChart, { type Series } from './TimeChart.vue'
import { blocked, statDomains, type Blocked, type BlockedCount } from './api'
import { count, day, percent } from './format'

// The mail that was refused or went to Junk for everybody as spam: why, when,
// from which servers and sender domains, and for which domains here. To find
// mail that should have come in: pick a server, a sender or a domain, and the
// page shows only that.

type Range = 'week' | 'month' | 'quarter'
const RANGES = [
  { value: 'week', label: '7 days' },
  { value: 'month', label: '30 days' },
  { value: 'quarter', label: '90 days' },
] as const
const DAYS: Record<Range, number> = { week: 7, month: 30, quarter: 90 }

const range = ref<Range>('month')
const domain = ref('')
const ip = ref('')
const sender = ref('')
const search = ref('')
const data = ref<Blocked | null>(null)
const domainNames = ref<string[]>([])
const error = ref('')
const loading = ref(false)
const start = ref(0)

let seq = 0
async function load() {
  const mine = ++seq
  loading.value = true
  try {
    const today = new Date(day(new Date()) + 'T00:00:00Z')
    const from = new Date(today.getTime() - (DAYS[range.value] - 1) * 86400_000)
    const [res, per] = await Promise.all([
      blocked(day(from), day(today), { domain: domain.value || undefined, ip: ip.value || undefined, sender: sender.value || undefined }),
      statDomains(day(from), day(today)),
    ])
    if (mine !== seq) return
    data.value = res
    start.value = from.getTime()
    domainNames.value = per.domains.map((d) => d.domain).sort()
    error.value = ''
  } catch (e) {
    if (mine === seq) error.value = (e as Error).message
  } finally {
    if (mine === seq) loading.value = false
  }
}
watch([range, domain, ip, sender], load)
onMounted(load)

// An address with a dot or a colon in it and only digits, dots, colons and
// hex is a server; anything else a sender domain.
function find() {
  const t = search.value.trim().toLowerCase()
  if (!t) return
  if (/^[0-9a-f:.]+$/.test(t) && (t.includes(':') || /^\d+(\.\d+){3}$/.test(t))) {
    ip.value = t
    sender.value = ''
  } else {
    sender.value = t.replace(/^.*@/, '')
    ip.value = ''
  }
  search.value = ''
}

// What happened: the first word of a reason.
const ACTIONS = [
  { key: 'refused', name: 'Refused', color: 'var(--bad)' },
  { key: 'junk', name: 'To Junk', color: 'var(--series-2)' },
  { key: 'deferred', name: 'Try again later', color: 'var(--warn)' },
] as const
const action = (reason: string) => reason.split(' ')[0]
const byAction = computed(() => {
  const out: Record<string, number> = {}
  for (const r of data.value?.reasons ?? []) out[action(r.value)] = (out[action(r.value)] ?? 0) + r.count
  return out
})

const times = computed(() => {
  const n = DAYS[range.value]
  return Array.from({ length: n }, (_, i) => (start.value + i * 86400_000) / 1000)
})
const series = computed<Series[]>(() => {
  const index = new Map((data.value?.days ?? []).map((d) => [d.day, d.counts]))
  return ACTIONS.map((a) => ({
    name: a.name,
    color: a.color,
    values: times.value.map((t) => {
      const counts = index.get(day(new Date(t * 1000))) ?? {}
      return Object.entries(counts).reduce((sum, [reason, n]) => (action(reason) === a.key ? sum + n : sum), 0)
    }),
  }))
})

// How a reason reads.
const WHY: Record<string, string> = {
  'refused policy': 'Refused: the recipient blocks the sender',
  'refused dmarc': 'Refused: DMARC of the sender says so',
  'refused spam': 'Refused by the spam filter',
  'deferred spam': 'Deferred by the spam filter',
  'refused virus': 'Refused: a virus',
  'refused attachment': 'Refused: an attachment that can harm',
  'junk dmarc': 'To Junk: DMARC of the sender says so',
  'junk filter': 'To Junk by the spam filter',
  'junk attachment': 'To Junk: a zip with a password',
}
function why(reason: string): string {
  if (WHY[reason]) return WHY[reason]
  const [act, kind, list] = reason.split(' ')
  if (kind === 'blocklist') return `${act === 'junk' ? 'To Junk' : 'Refused'}: on ${list}`
  return reason
}

const total = computed(() => data.value?.total ?? 0)
const tiles = computed(() =>
  data.value
    ? [
        { label: 'Blocked', value: count(total.value), note: 'messages, once for each domain here' },
        ...ACTIONS.map((a) => ({ label: a.name, value: count(byAction.value[a.key] ?? 0), note: percent(byAction.value[a.key] ?? 0, total.value) })),
      ]
    : [],
)
const filtered = computed(() => [
  ...(ip.value ? [{ label: `Server ${ip.value}`, clear: () => (ip.value = '') }] : []),
  ...(sender.value ? [{ label: `Sender ${sender.value}`, clear: () => (sender.value = '') }] : []),
])
const lists = computed(() => [
  { title: 'Servers', head: 'IP address', rows: data.value?.servers ?? [], pick: (r: BlockedCount) => ((ip.value = r.value), (sender.value = '')) },
  { title: 'Sender domains', head: 'Domain', rows: data.value?.senders ?? [], pick: (r: BlockedCount) => ((sender.value = r.value), (ip.value = '')) },
])
</script>

<template>
  <div class="grid gap-6">
    <div class="flex flex-wrap items-center gap-3">
      <Segmented v-model="range" :options="[...RANGES]" aria-label="Time" />
      <NativeSelect v-model="domain" size="sm" aria-label="Domain" class="w-56">
        <NativeSelectOption value="">All domains</NativeSelectOption>
        <NativeSelectOption v-for="d in domainNames" :key="d" :value="d">{{ d }}</NativeSelectOption>
      </NativeSelect>
      <form class="flex gap-2" @submit.prevent="find">
        <Input v-model="search" class="h-8 w-64" placeholder="Server IP or sender domain" aria-label="Server IP or sender domain" />
        <Button type="submit" size="sm" variant="outline">Find</Button>
      </form>
      <Button v-for="f in filtered" :key="f.label" size="sm" variant="secondary" :title="`Show all, not only ${f.label}`" @click="f.clear">
        {{ f.label }} <X aria-hidden="true" />
      </Button>
      <span v-if="loading" class="text-xs text-muted-foreground" aria-live="polite">Loading…</span>
    </div>

    <Notice v-if="error" kind="bad" title="The figures did not come">{{ error }}</Notice>

    <div v-if="tiles.length" class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
      <div v-for="t in tiles" :key="t.label" class="rounded-lg border bg-card p-3">
        <div class="text-xs text-muted-foreground">{{ t.label }}</div>
        <div class="text-2xl font-semibold tabular-nums">{{ t.value }}</div>
        <div class="text-xs text-muted-foreground tabular-nums">{{ t.note }}</div>
      </div>
    </div>

    <Card>
      <CardHeader>
        <CardTitle>Spam that was blocked</CardTitle>
        <CardDescription>
          Mail that the server refused, or put in Junk for everybody. Refused mail is not kept: the sending server got an error and
          tells its sender. The server keeps this for 90 days.
        </CardDescription>
      </CardHeader>
      <CardContent class="grid gap-8 xl:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
        <TimeChart label="Messages per day" :times="times" :series="series" days stacked />
        <div class="min-w-0">
          <h4 class="mb-2 text-sm font-medium">Why</h4>
          <p v-if="!data?.reasons.length" class="text-sm text-muted-foreground">Nothing was blocked in this time.</p>
          <ul v-else class="grid gap-1.5 text-sm">
            <li v-for="r in data.reasons" :key="r.value" class="grid grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-x-3">
              <div class="min-w-0">
                <div class="truncate" :title="r.value">{{ why(r.value) }}</div>
                <div class="mt-0.5 h-1.5 rounded-full bg-muted">
                  <div class="h-1.5 rounded-full" :style="{ width: `${Math.max(1, (r.count / total) * 100)}%`, background: ACTIONS.find((a) => a.key === action(r.value))?.color }" />
                </div>
              </div>
              <span class="text-right font-semibold tabular-nums">{{ count(r.count) }}</span>
              <span class="w-10 text-right text-xs tabular-nums text-muted-foreground">{{ percent(r.count, total) }}</span>
            </li>
          </ul>
        </div>
      </CardContent>
    </Card>

    <div class="grid items-start gap-6 xl:grid-cols-2">
      <Card v-for="l in lists" :key="l.title">
        <CardHeader>
          <CardTitle>{{ l.title }}</CardTitle>
          <CardDescription>Those with the most blocked mail. Pick one to see only its mail.</CardDescription>
        </CardHeader>
        <CardContent>
          <p v-if="!l.rows.length" class="text-sm text-muted-foreground">None in this time.</p>
          <Table v-else>
            <TableHeader>
              <TableRow>
                <TableHead>{{ l.head }}</TableHead>
                <TableHead>Why</TableHead>
                <TableHead class="text-right">Messages</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="r in l.rows.slice(0, 25)" :key="r.value">
                <TableCell class="font-mono text-xs">
                  <button type="button" class="text-left hover:underline" @click="l.pick(r)">{{ r.value || '(bounce)' }}</button>
                </TableCell>
                <TableCell class="whitespace-normal text-xs text-muted-foreground">{{ r.reasons.map(why).join(', ') }}</TableCell>
                <TableCell class="text-right tabular-nums">{{ count(r.count) }}</TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </CardContent>
      </Card>
    </div>
  </div>
</template>
