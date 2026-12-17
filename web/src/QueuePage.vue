<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { RefreshCw, RotateCcw, Trash2 } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import Notice from './components/Notice.vue'
import { ApiError, failed, queue, queueTotals, removeFailed, removeWaiting, retryFailed, retryWaiting, type Failed, type QueueTotals, type Waiting } from './api'
import { bytes, count, since, when } from './format'

// What goes out and is not everywhere yet, who sends most, and what the
// server could not take in. Retry and remove act on one message.

const totals = ref<QueueTotals | null>(null)
const waiting = ref<Waiting[]>([])
const next = ref<string | null>(null)
const broken = ref<Failed[]>([])
// A Misiv server from before 2026-12-17 has no folder failed in its API.
const noFailed = ref(false)
const error = ref('')
const done = ref('')
const busy = ref(false)

async function load() {
  busy.value = true
  try {
    const [t, q, f] = await Promise.all([
      queueTotals(),
      queue(),
      failed().catch((e) => {
        if (e instanceof ApiError && (e.status === 400 || e.status === 404)) return null
        throw e
      }),
    ])
    totals.value = t
    waiting.value = q.messages
    next.value = q.next
    noFailed.value = f === null
    broken.value = f?.messages ?? []
    error.value = ''
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

async function more() {
  if (!next.value) return
  try {
    const q = await queue(next.value)
    waiting.value.push(...q.messages)
    next.value = q.next
  } catch (e) {
    error.value = (e as Error).message
  }
}

async function act(what: () => Promise<unknown>, said: string) {
  done.value = ''
  try {
    await what()
    done.value = said
  } catch (e) {
    error.value = (e as Error).message
  }
  await load()
}

const retry = (m: Waiting) => act(() => retryWaiting(m.id), `Message ${m.id} is tried again now.`)
function remove(m: Waiting) {
  if (!confirm(`Take message ${m.id} from ${m.sender || 'the server'} out of the queue? Nobody gets it any more, and the sender hears nothing.`)) return
  act(() => removeWaiting(m.id), `Message ${m.id} is out of the queue.`)
}
const retryBroken = (m: Failed) => act(() => retryFailed(m.name), `${m.name} is put back and tried again.`)
function removeBroken(m: Failed) {
  if (!confirm(`Remove ${m.name}? The message is gone for good.`)) return
  act(() => removeFailed(m.name), `${m.name} is removed.`)
}

let timer: number | undefined
onMounted(() => {
  load()
  timer = window.setInterval(() => {
    if (document.visibilityState === 'visible' && !busy.value) load()
  }, 30_000)
})
onBeforeUnmount(() => window.clearInterval(timer))
</script>

<template>
  <div class="grid gap-6">
    <div class="flex flex-wrap items-center gap-3">
      <p class="text-sm">
        <strong class="tabular-nums">{{ totals ? count(totals.messages) : '–' }}</strong>
        {{ totals?.messages === 1 ? 'message waits' : 'messages wait' }} for somebody.
      </p>
      <Button variant="outline" size="sm" :disabled="busy" @click="load"><RefreshCw aria-hidden="true" />Refresh</Button>
    </div>

    <Notice v-if="error" kind="bad" title="That did not work">{{ error }}</Notice>
    <Notice v-if="done" kind="ok">{{ done }}</Notice>

    <div v-if="totals && totals.messages" class="grid items-start gap-6 xl:grid-cols-2">
      <Card>
        <CardHeader>
          <CardTitle>Accounts with most</CardTitle>
          <CardDescription>One that sends far more than usual is often an account that others got into.</CardDescription>
        </CardHeader>
        <CardContent>
          <Table>
            <TableHeader>
              <TableRow><TableHead>Account</TableHead><TableHead class="text-right">Messages</TableHead><TableHead class="text-right">Oldest</TableHead></TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="a in totals.accounts" :key="a.account">
                <TableCell>{{ a.account }}</TableCell>
                <TableCell class="text-right tabular-nums">{{ count(a.messages) }}</TableCell>
                <TableCell class="text-right" :title="when(a.oldestAt)">{{ since(a.oldestAt) }}</TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>Domains with most</CardTitle>
          <CardDescription>The domains of the recipients who wait.</CardDescription>
        </CardHeader>
        <CardContent>
          <Table>
            <TableHeader>
              <TableRow><TableHead>Domain</TableHead><TableHead class="text-right">Messages</TableHead><TableHead class="text-right">Oldest</TableHead></TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="d in totals.domains" :key="d.domain">
                <TableCell>{{ d.domain }}</TableCell>
                <TableCell class="text-right tabular-nums">{{ count(d.messages) }}</TableCell>
                <TableCell class="text-right" :title="when(d.oldestAt)">{{ since(d.oldestAt) }}</TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </CardContent>
      </Card>
    </div>

    <Card>
      <CardHeader>
        <CardTitle>Waiting</CardTitle>
        <CardDescription>A server that says no for now gets it again after 2, 5, 10, 20 and 40 minutes, an hour, and then every two hours. After five days the sender hears that it did not arrive.</CardDescription>
      </CardHeader>
      <CardContent>
        <p v-if="!waiting.length" class="text-sm text-muted-foreground">Nothing waits: everything went out.</p>
        <Table v-else>
          <TableHeader>
            <TableRow>
              <TableHead>Message</TableHead>
              <TableHead>For</TableHead>
              <TableHead class="text-right">Size</TableHead>
              <TableHead><span class="sr-only">Actions</span></TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="m in waiting" :key="m.id" class="align-top">
              <TableCell class="whitespace-normal">
                <div class="font-medium">{{ m.sender || '(no sender)' }}</div>
                <div class="text-xs text-muted-foreground">
                  #{{ m.id }}, <span :title="when(m.createdAt)">{{ since(m.createdAt) }}</span>
                  <template v-if="m.account"> by {{ m.account }}</template>
                  <template v-else-if="m.forwardedFor"> forwarded for {{ m.forwardedFor }}</template>
                  <template v-else> by the server</template>
                </div>
              </TableCell>
              <TableCell class="whitespace-normal">
                <div v-for="d in m.deliveries" :key="d.domain" class="mb-1.5 last:mb-0">
                  <div v-for="r in d.recipients" :key="r.address">{{ r.address }}</div>
                  <div class="text-xs text-muted-foreground">
                    {{ d.attempts }} {{ d.attempts === 1 ? 'try' : 'tries' }}, next <span :title="when(d.nextAttemptAt)">{{ since(d.nextAttemptAt) }}</span>
                  </div>
                  <div v-for="r in d.recipients.filter((r) => r.reply)" :key="`${r.address}-reply`" class="font-mono text-xs break-all text-muted-foreground">
                    {{ r.server }}: {{ r.reply }}
                  </div>
                </div>
              </TableCell>
              <TableCell class="text-right tabular-nums">{{ bytes(m.sizeBytes) }}</TableCell>
              <TableCell class="text-right whitespace-nowrap">
                <Button variant="ghost" size="icon-sm" :title="`Try message ${m.id} again now`" :aria-label="`Try message ${m.id} again now`" @click="retry(m)"><RotateCcw /></Button>
                <Button variant="ghost" size="icon-sm" :title="`Take message ${m.id} out`" :aria-label="`Take message ${m.id} out`" @click="remove(m)"><Trash2 /></Button>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
        <Button v-if="next" variant="outline" size="sm" class="mt-3" @click="more">More</Button>
      </CardContent>
    </Card>

    <Card>
      <CardHeader>
        <CardTitle>Could not be taken in</CardTitle>
        <CardDescription>Messages in the folder failed: the server could not get them out of the queue folder. The log says more.</CardDescription>
      </CardHeader>
      <CardContent>
        <p v-if="noFailed" class="text-sm text-muted-foreground">This version of Misiv server does not keep them apart yet.</p>
        <p v-else-if="!broken.length" class="text-sm text-muted-foreground">None.</p>
        <Table v-else>
          <TableHeader>
            <TableRow>
              <TableHead>Message</TableHead>
              <TableHead>Why</TableHead>
              <TableHead class="text-right">Size</TableHead>
              <TableHead><span class="sr-only">Actions</span></TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="m in broken" :key="m.name" class="align-top">
              <TableCell class="whitespace-normal">
                <div class="flex items-center gap-2">
                  <Badge variant="outline">{{ m.kind === 'in' ? 'came in' : 'to send' }}</Badge>
                  <span class="font-mono text-xs">{{ m.name }}</span>
                </div>
                <div v-if="m.sender" class="mt-1 text-xs text-muted-foreground">from {{ m.sender }} to {{ m.recipients.join(', ') }}</div>
                <div class="text-xs text-muted-foreground">failed <span :title="when(m.failedAt)">{{ since(m.failedAt) }}</span></div>
              </TableCell>
              <TableCell class="font-mono text-xs break-all whitespace-normal">{{ m.reason }}</TableCell>
              <TableCell class="text-right tabular-nums">{{ bytes(m.sizeBytes) }}</TableCell>
              <TableCell class="text-right whitespace-nowrap">
                <Button variant="ghost" size="icon-sm" :title="`Put ${m.name} back`" :aria-label="`Put ${m.name} back`" @click="retryBroken(m)"><RotateCcw /></Button>
                <Button variant="ghost" size="icon-sm" :title="`Remove ${m.name}`" :aria-label="`Remove ${m.name}`" @click="removeBroken(m)"><Trash2 /></Button>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </CardContent>
    </Card>
  </div>
</template>
