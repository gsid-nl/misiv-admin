<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import Segmented from './components/Segmented.vue'
import Notice from './components/Notice.vue'
import BarList, { type Bar } from './BarList.vue'
import { accountClients, clients, statDomains, type AccountClient, type ClientRow, type Clients } from './api'
import { count, day, percent } from './format'

// The mail programs that accounts log in with: which program and version,
// on which system, and how they connect. The server keeps them per account
// and per day; a program says what it is with ID in IMAP, User-Agent in
// JMAP, and in the header of a message it sends. ManageSieve cannot say it.

type Range = 'week' | 'month' | 'quarter' | 'year'
const RANGES = [
  { value: 'week', label: '7 days' },
  { value: 'month', label: '30 days' },
  { value: 'quarter', label: '90 days' },
  { value: 'year', label: '365 days' },
] as const
const DAYS: Record<Range, number> = { week: 7, month: 30, quarter: 90, year: 365 }

const range = ref<Range>('month')
const domain = ref('')
const data = ref<Clients | null>(null)
const domainNames = ref<string[]>([])
const error = ref('')
const loading = ref(false)

function period() {
  const today = new Date(day(new Date()) + 'T00:00:00Z')
  const from = new Date(today.getTime() - (DAYS[range.value] - 1) * 86400_000)
  return { from: day(from), to: day(today) }
}

let seq = 0
async function load() {
  const mine = ++seq
  loading.value = true
  try {
    const { from, to } = period()
    const [res, per] = await Promise.all([clients(from, to, domain.value || undefined), statDomains(from, to)])
    if (mine !== seq) return
    data.value = res
    domainNames.value = per.domains.map((d) => d.domain).sort()
    error.value = ''
  } catch (e) {
    if (mine === seq) error.value = (e as Error).message
  } finally {
    if (mine === seq) loading.value = false
  }
}
watch([range, domain], load)
onMounted(load)

const PROTOCOLS: Record<string, string> = { imap: 'IMAP', jmap: 'JMAP', submission: 'Sending (465, 587)', managesieve: 'ManageSieve' }
const SECURITY: Record<string, string> = { tls: 'TLS from the start', starttls: 'STARTTLS', none: 'Not encrypted' }
const unknown = (s: string | undefined, what = 'Did not say') => (s ? s : what)

const of = computed(() => data.value?.accounts ?? 0)
const bars = (rows: ClientRow[] | undefined, name: (r: ClientRow) => string, note?: (r: ClientRow) => string | undefined, limit = 15): Bar[] =>
  (rows ?? []).slice(0, limit).map((r) => ({ key: JSON.stringify(r), name: name(r), note: note?.(r), accounts: r.accounts, logins: r.logins }))

const programs = computed(() => bars(data.value?.programs, (r) => unknown(r.program)))
const versions = computed(() => bars(data.value?.versions, (r) => unknown(r.program), (r) => r.version || undefined, 25))
const systems = computed(() => bars(data.value?.systems, (r) => unknown(r.os, 'Not known')))
const systemVersions = computed(() => bars(data.value?.systemVersions, (r) => unknown(r.os, 'Not known'), (r) => r.osVersion || undefined, 25))
const protocols = computed(() => bars(data.value?.protocols, (r) => PROTOCOLS[r.protocol ?? ''] ?? r.protocol ?? ''))
const security = computed(() =>
  bars(data.value?.security, (r) => SECURITY[r.security ?? ''] ?? r.security ?? '', (r) => PROTOCOLS[r.protocol ?? ''] ?? r.protocol),
)
const tlsVersions = computed(() => bars(data.value?.tlsVersions, (r) => (r.tlsVersion ? `TLS ${r.tlsVersion}` : 'Not known (behind a proxy, or none)')))
const ipVersions = computed(() => bars(data.value?.ipVersions, (r) => `IPv${r.ipVersion}`))

const plain = computed(() => data.value?.security.filter((r) => r.security === 'none').reduce((a, r) => a + r.accounts, 0) ?? 0)
const tiles = computed(() => {
  const d = data.value
  if (!d) return []
  const told = d.programs.filter((r) => r.program).reduce((a, r) => a + r.accounts, 0)
  return [
    { label: 'Accounts that logged in', value: count(d.accounts), note: `${count(d.logins)} logins` },
    { label: 'Programs', value: count(d.programs.filter((r) => r.program).length), note: `${count(d.versions.filter((r) => r.program).length)} versions` },
    { label: 'Said what they are', value: percent(Math.min(told, d.accounts), d.accounts), note: 'of the accounts, at least once' },
    { label: 'Not encrypted', value: count(plain.value), note: plain.value ? 'accounts, see Connections' : 'every connection was encrypted' },
  ]
})

// One account: its programs over the same time.
const address = ref('')
const shown = ref('')
const list = ref<AccountClient[] | null>(null)
const accountError = ref('')
async function lookUp() {
  const a = address.value.trim()
  if (!a) return
  try {
    const { from, to } = period()
    const res = await accountClients(a, from, to)
    shown.value = res.address
    list.value = res.clients
    accountError.value = ''
  } catch (e) {
    list.value = null
    accountError.value = (e as Error).message
  }
}
watch(range, () => {
  if (list.value) lookUp()
})
</script>

<template>
  <div class="grid gap-6">
    <div class="flex flex-wrap items-center gap-3">
      <Segmented v-model="range" :options="[...RANGES]" aria-label="Time" />
      <NativeSelect v-model="domain" size="sm" aria-label="Domain" class="w-56">
        <NativeSelectOption value="">All domains</NativeSelectOption>
        <NativeSelectOption v-for="d in domainNames" :key="d" :value="d">{{ d }}</NativeSelectOption>
      </NativeSelect>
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
        <CardTitle>Mail programs</CardTitle>
        <CardDescription>
          What the programs say they are: with ID in IMAP, with User-Agent in JMAP, and in the header of a message they send. Outlook says
          nothing over IMAP, and ManageSieve has no way to say it: those are under "Did not say". A bar is the share of the accounts.
        </CardDescription>
      </CardHeader>
      <CardContent class="grid gap-8 lg:grid-cols-2">
        <BarList title="Programs" :bars="programs" :of="of" />
        <BarList title="Versions" :bars="versions" :of="of" />
      </CardContent>
    </Card>

    <Card>
      <CardHeader>
        <CardTitle>Systems</CardTitle>
        <CardDescription>The system a program runs on, when it says so. Windows 11 calls itself Windows 10.</CardDescription>
      </CardHeader>
      <CardContent class="grid gap-8 lg:grid-cols-2">
        <BarList title="Systems" :bars="systems" :of="of" />
        <BarList title="Versions" :bars="systemVersions" :of="of" />
      </CardContent>
    </Card>

    <Card>
      <CardHeader>
        <CardTitle>Connections</CardTitle>
        <CardDescription>
          How programs came in: the protocol, the encryption, and IPv4 or IPv6. JMAP behind a web server gets TLS from that server,
          which does not pass on its version.
        </CardDescription>
      </CardHeader>
      <CardContent class="grid gap-8 lg:grid-cols-2 2xl:grid-cols-4">
        <BarList title="Protocols" :bars="protocols" :of="of" />
        <BarList title="Encryption" :bars="security" :of="of" />
        <BarList title="TLS versions" :bars="tlsVersions" :of="of" />
        <BarList title="IP" :bars="ipVersions" :of="of" />
      </CardContent>
    </Card>

    <Card>
      <CardHeader>
        <CardTitle>One account</CardTitle>
        <CardDescription>Its programs in this time, the one used last first.</CardDescription>
      </CardHeader>
      <CardContent class="grid gap-4">
        <form class="flex max-w-md gap-2" @submit.prevent="lookUp">
          <Input v-model="address" type="email" placeholder="ada@example.com" aria-label="Address" />
          <Button type="submit" size="sm" variant="outline">Show</Button>
        </form>
        <Notice v-if="accountError" kind="bad" title="Not found">{{ accountError }}</Notice>
        <p v-else-if="list && !list.length" class="text-sm text-muted-foreground">{{ shown }} did not log in in this time.</p>
        <Table v-else-if="list">
          <TableHeader>
            <TableRow>
              <TableHead>Program</TableHead>
              <TableHead>System</TableHead>
              <TableHead>Protocol</TableHead>
              <TableHead>Encryption</TableHead>
              <TableHead>IP</TableHead>
              <TableHead>Days</TableHead>
              <TableHead class="text-right">Logins</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="c in list" :key="JSON.stringify(c)">
              <TableCell>{{ unknown(c.program) }} <span class="text-xs text-muted-foreground">{{ c.version }}</span></TableCell>
              <TableCell>{{ unknown(c.os, '–') }} <span class="text-xs text-muted-foreground">{{ c.osVersion }}</span></TableCell>
              <TableCell>{{ PROTOCOLS[c.protocol] ?? c.protocol }}</TableCell>
              <TableCell>{{ SECURITY[c.security] ?? c.security }}<span v-if="c.tlsVersion" class="text-xs text-muted-foreground"> TLS {{ c.tlsVersion }}</span></TableCell>
              <TableCell>IPv{{ c.ipVersion }}</TableCell>
              <TableCell class="tabular-nums">{{ c.firstDay === c.lastDay ? c.lastDay : `${c.firstDay} to ${c.lastDay}` }}</TableCell>
              <TableCell class="text-right tabular-nums">{{ count(c.logins) }}</TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </CardContent>
    </Card>
  </div>
</template>
