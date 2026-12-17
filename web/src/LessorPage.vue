<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Pause, Play, RefreshCw, RotateCcw, Trash2 } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import Segmented from './components/Segmented.vue'
import Notice from './components/Notice.vue'
import TimeChart, { type Series } from './TimeChart.vue'
import {
  lessorDelete,
  lessorHistory,
  lessorMessages,
  lessorPause,
  lessorPurgeFailed,
  lessorQueues,
  lessorReplay,
  lessorReplayFailed,
  lessorWorkers,
  type History,
  type LessorMessage,
  type LessorQueue,
  type LessorWorker,
  type Period,
} from './api'
import { count, seconds, since, when } from './format'

// LessorMQ, through which Misiv server sends: what its queues did, how long
// messages waited for a worker and how long they ran, the queues now, and
// per queue its workers and its failed messages, which can be tried again
// or deleted.

const PERIODS = [
  { value: '1h', label: 'Hour' },
  { value: '6h', label: '6 hours' },
  { value: '24h', label: '24 hours' },
  { value: '7d', label: '7 days' },
] as const

const period = ref<Period>('1h')
const history = ref<History | null>(null)
const queues = ref<LessorQueue[]>([])
const picked = ref<string | null>(null)
const workers = ref<LessorWorker[]>([])
const failed = ref<LessorMessage[]>([])
const failedNext = ref<string | null>(null)
const error = ref('')
const done = ref('')
const busy = ref(false)

async function load() {
  busy.value = true
  try {
    const [h, qs] = await Promise.all([lessorHistory(period.value, picked.value ?? undefined), lessorQueues()])
    history.value = h
    queues.value = qs.items.sort((a, b) => a.name.localeCompare(b.name))
    if (picked.value && !queues.value.some((q) => q.name === picked.value)) picked.value = null
    if (picked.value) {
      const [w, f] = await Promise.all([lessorWorkers(picked.value), lessorMessages(picked.value, 'failed')])
      workers.value = w.items
      failed.value = f.items
      failedNext.value = f.next_cursor
    }
    error.value = ''
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

async function moreFailed() {
  if (!picked.value || !failedNext.value) return
  try {
    const f = await lessorMessages(picked.value, 'failed', failedNext.value)
    failed.value.push(...f.items)
    failedNext.value = f.next_cursor
  } catch (e) {
    error.value = (e as Error).message
  }
}

watch([period, picked], load)

let timer: number | undefined
onMounted(() => {
  load()
  timer = window.setInterval(() => {
    if (document.visibilityState === 'visible' && !busy.value) load()
  }, 30_000)
})
onBeforeUnmount(() => window.clearInterval(timer))

async function act(what: () => Promise<unknown>, said: string) {
  done.value = ''
  try {
    await what()
    if (said) done.value = said
  } catch (e) {
    error.value = (e as Error).message
  }
  await load()
}

const pause = (q: LessorQueue) =>
  act(() => lessorPause(q.name, !q.settings.paused), q.settings.paused ? `${q.name} gives out messages again.` : `${q.name} is paused: messages still come in, no worker gets one.`)
const replay = (m: LessorMessage) => act(() => lessorReplay(m.id), `Message ${m.id} is tried again.`)
function remove(m: LessorMessage) {
  if (!confirm(`Delete message ${m.id}? It is gone for good.`)) return
  act(() => lessorDelete(m.id), `Message ${m.id} is deleted.`)
}
function replayAll(queue: string) {
  if (!confirm(`Try every failed message of ${queue} again?`)) return
  act(async () => {
    const r = await lessorReplayFailed(queue)
    done.value = `${count(r.count)} messages of ${queue} are tried again.`
  }, '')
}
function purgeAll(queue: string) {
  if (!confirm(`Delete every failed message of ${queue}? They are gone for good.`)) return
  act(async () => {
    const r = await lessorPurgeFailed(queue)
    done.value = `${count(r.count)} failed messages of ${queue} are deleted.`
  }, '')
}

const times = computed(() => history.value?.buckets.map((b) => Date.parse(b.at) / 1000) ?? [])
const per = (name: string, color: string, value: (b: History['buckets'][number]) => number | null): Series => ({
  name,
  color,
  values: history.value?.buckets.map(value) ?? [],
})
const charts = computed(() => [
  {
    label: 'Messages',
    format: undefined,
    total: true,
    series: [
      per('Published', 'var(--series-1)', (b) => b.published),
      per('Completed', 'var(--series-2)', (b) => b.completed),
      per('Failed for good', 'var(--series-3)', (b) => b.dead_lettered),
    ],
  },
  {
    label: 'Time of the slowest 5% (p95)',
    format: seconds,
    total: false,
    series: [per('Waited for a worker', 'var(--series-1)', (b) => b.wait_seconds?.p95 ?? null), per('Ran', 'var(--series-2)', (b) => b.run_seconds?.p95 ?? null)],
  },
])

const tiles = computed(() => {
  const t = history.value?.totals
  const now = queues.value.reduce(
    (a, q) => ({ ready: a.ready + q.stats.ready + q.stats.delayed, failed: a.failed + q.stats.failed, workers: a.workers + q.stats.workers }),
    { ready: 0, failed: 0, workers: 0 },
  )
  return [
    { label: 'Published', value: t ? count(t.published) : '–', note: picked.value ?? 'all queues' },
    { label: 'Completed', value: t ? count(t.completed) : '–', note: t?.run_seconds ? `${seconds(t.run_seconds.avg)} on average` : 'none' },
    { label: 'Waited for a worker', value: t?.wait_seconds ? seconds(t.wait_seconds.p95) : '–', note: t?.wait_seconds ? `p95, at most ${seconds(t.wait_seconds.max)}` : 'none completed' },
    { label: 'Waiting now', value: count(now.ready), note: `${count(now.workers)} workers` },
    { label: 'Failed now', value: count(now.failed), note: now.failed ? 'see the queue' : 'nothing', bad: now.failed > 0 },
  ]
})

const body = (m: LessorMessage) => (typeof m.body === 'string' ? m.body : JSON.stringify(m.body, null, 2))
</script>

<template>
  <div class="grid gap-6">
    <div class="flex flex-wrap items-center gap-3">
      <Segmented v-model="period" :options="[...PERIODS]" aria-label="Time" />
      <Badge v-if="picked" variant="outline" class="gap-1.5">
        Queue {{ picked }}
        <button type="button" class="text-muted-foreground hover:text-foreground" aria-label="All queues" @click="picked = null">×</button>
      </Badge>
      <Button variant="outline" size="sm" :disabled="busy" @click="load"><RefreshCw aria-hidden="true" />Refresh</Button>
    </div>

    <Notice v-if="error" kind="bad" title="That did not work">{{ error }}</Notice>
    <Notice v-if="done" kind="ok">{{ done }}</Notice>

    <div class="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-5">
      <div v-for="t in tiles" :key="t.label" class="rounded-lg border bg-card p-3">
        <div class="text-xs text-muted-foreground">{{ t.label }}</div>
        <div class="text-2xl font-semibold tabular-nums">{{ t.value }}</div>
        <div :class="['truncate text-xs tabular-nums', t.bad ? 'font-medium text-bad' : 'text-muted-foreground']">{{ t.note }}</div>
      </div>
    </div>

    <Card>
      <CardContent class="grid gap-8 lg:grid-cols-2">
        <TimeChart v-for="c in charts" :key="c.label" :label="c.label" :times="times" :series="c.series" :format="c.format" :total="c.total" />
      </CardContent>
    </Card>

    <Card>
      <CardHeader>
        <CardTitle>Queues</CardTitle>
        <CardDescription>Pick a queue for its figures, its workers and its failed messages.</CardDescription>
      </CardHeader>
      <CardContent>
        <p v-if="!queues.length" class="text-sm text-muted-foreground">There are no queues yet.</p>
        <Table v-else>
          <TableHeader>
            <TableRow>
              <TableHead>Queue</TableHead>
              <TableHead class="text-right">Ready</TableHead>
              <TableHead class="text-right">Later</TableHead>
              <TableHead class="text-right">Running</TableHead>
              <TableHead class="text-right">Failed</TableHead>
              <TableHead class="text-right">Completed</TableHead>
              <TableHead class="text-right">Oldest waits</TableHead>
              <TableHead class="text-right">Workers</TableHead>
              <TableHead><span class="sr-only">Actions</span></TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="q in queues" :key="q.name" :data-state="q.name === picked ? 'selected' : undefined">
              <TableCell>
                <button type="button" class="font-medium hover:underline" @click="picked = picked === q.name ? null : q.name">{{ q.name }}</button>
                <Badge v-if="q.settings.paused" variant="outline" class="ml-2 border-warn/40 bg-warn-bg text-warn">paused</Badge>
              </TableCell>
              <TableCell class="text-right tabular-nums">{{ count(q.stats.ready) }}</TableCell>
              <TableCell class="text-right tabular-nums">{{ count(q.stats.delayed) }}</TableCell>
              <TableCell class="text-right tabular-nums">{{ count(q.stats.processing) }}</TableCell>
              <TableCell :class="['text-right tabular-nums', q.stats.failed ? 'font-medium text-bad' : '']">{{ count(q.stats.failed) }}</TableCell>
              <TableCell class="text-right tabular-nums">{{ count(q.stats.completed) }}</TableCell>
              <TableCell class="text-right tabular-nums">{{ q.stats.ready ? seconds(q.stats.oldest_ready_seconds) : '–' }}</TableCell>
              <TableCell class="text-right tabular-nums">{{ count(q.stats.workers) }}</TableCell>
              <TableCell class="text-right">
                <Button variant="ghost" size="sm" @click="pause(q)">
                  <component :is="q.settings.paused ? Play : Pause" aria-hidden="true" />{{ q.settings.paused ? 'Resume' : 'Pause' }}
                </Button>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </CardContent>
    </Card>

    <div v-if="picked" class="grid items-start gap-6 xl:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
      <Card>
        <CardHeader>
          <CardTitle>Workers of {{ picked }}</CardTitle>
          <CardDescription>Who claimed in the last ten minutes, or holds a message.</CardDescription>
        </CardHeader>
        <CardContent>
          <p v-if="!workers.length" class="text-sm text-muted-foreground">No worker lately.</p>
          <Table v-else>
            <TableHeader>
              <TableRow>
                <TableHead>Worker</TableHead>
                <TableHead class="text-right">Running</TableHead>
                <TableHead class="text-right">Last claim</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="w in workers" :key="w.consumer">
                <TableCell class="whitespace-normal">
                  <div class="flex items-center gap-2">
                    <span class="font-mono text-xs">{{ w.consumer }}</span>
                    <Badge v-if="w.waiting" variant="outline">waits</Badge>
                    <Badge v-else-if="!w.active" variant="outline" class="text-muted-foreground">quiet</Badge>
                  </div>
                  <div v-if="w.client || w.address" class="text-xs text-muted-foreground">{{ [w.client, w.address].filter(Boolean).join(', ') }}</div>
                </TableCell>
                <TableCell class="text-right tabular-nums">{{ w.processing }}</TableCell>
                <TableCell class="text-right">
                  <span v-if="w.last_claim_at" :title="when(w.last_claim_at)">{{ since(w.last_claim_at) }}</span>
                  <span v-else>–</span>
                </TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Failed in {{ picked }}</CardTitle>
          <CardDescription>Messages that no worker could do, after all their attempts.</CardDescription>
        </CardHeader>
        <CardContent class="grid gap-3">
          <div v-if="failed.length" class="flex flex-wrap gap-2">
            <Button variant="outline" size="sm" @click="replayAll(picked)"><RotateCcw aria-hidden="true" />Try all again</Button>
            <Button variant="destructive" size="sm" @click="purgeAll(picked)"><Trash2 aria-hidden="true" />Delete all</Button>
          </div>
          <p v-if="!failed.length" class="text-sm text-muted-foreground">None.</p>
          <Table v-else>
            <TableHeader>
              <TableRow>
                <TableHead>Message</TableHead>
                <TableHead>Why</TableHead>
                <TableHead><span class="sr-only">Actions</span></TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="m in failed" :key="m.id" class="align-top">
                <TableCell class="whitespace-normal">
                  <div class="font-mono text-xs">{{ m.id }}</div>
                  <div class="text-xs text-muted-foreground">
                    {{ m.attempts }} of {{ m.max_attempts }} attempts<template v-if="m.failed_at">, failed <span :title="when(m.failed_at)">{{ since(m.failed_at) }}</span></template>
                  </div>
                  <details class="mt-1 text-xs">
                    <summary class="cursor-pointer text-muted-foreground">Body</summary>
                    <pre class="mt-1 max-h-60 overflow-auto rounded-md bg-muted p-2 whitespace-pre-wrap break-all">{{ body(m) }}</pre>
                  </details>
                </TableCell>
                <TableCell class="whitespace-normal">
                  <template v-if="m.last_error">
                    <div class="font-mono text-xs">{{ m.last_error.type }}</div>
                    <div class="text-xs break-words text-muted-foreground">{{ m.last_error.message }}</div>
                  </template>
                  <span v-else class="text-muted-foreground">–</span>
                </TableCell>
                <TableCell class="text-right whitespace-nowrap">
                  <Button variant="ghost" size="icon-sm" :title="`Try ${m.id} again`" :aria-label="`Try ${m.id} again`" @click="replay(m)"><RotateCcw /></Button>
                  <Button variant="ghost" size="icon-sm" :title="`Delete ${m.id}`" :aria-label="`Delete ${m.id}`" @click="remove(m)"><Trash2 /></Button>
                </TableCell>
              </TableRow>
            </TableBody>
          </Table>
          <Button v-if="failedNext" variant="outline" size="sm" class="w-fit" @click="moreFailed">More</Button>
        </CardContent>
      </Card>
    </div>
  </div>
</template>
