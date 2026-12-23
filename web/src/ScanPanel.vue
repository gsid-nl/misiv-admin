<script setup lang="ts">
import { computed, ref } from 'vue'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import FormField from './components/FormField.vue'
import Notice from './components/Notice.vue'
import { ApiError, spamLearn, spamScan, type Outcome, type ScanRequest, type ScanResult } from './api'
import { bytes } from './format'

// Scan: paste a message as it came in, with all its headers, and see what the
// server would make of it: SPF, DKIM, DMARC and ARC, the blocklists, the age
// of the domain, and the scores of the filters. Nothing is delivered. Then
// teach the filter of everybody that it is spam, or that it is not.

const OUTCOME: Record<Outcome, { name: string; cls: string }> = {
  inbox: { name: 'Inbox', cls: 'bg-ok-bg text-ok' },
  junk: { name: 'Junk', cls: 'bg-warn-bg text-warn' },
  refused: { name: 'Refused', cls: 'bg-bad-bg text-bad' },
  deferred: { name: 'Deferred', cls: 'bg-muted text-muted-foreground' },
}

const text = ref('')
const file = ref<File | null>(null)
const fields = ref<Required<ScanRequest>>({ ip: '', helo: '', from: '', to: '' })
const busy = ref(false)
const error = ref('')
const result = ref<ScanResult | null>(null)
const learned = ref<{ kind: 'ok' | 'info'; text: string } | null>(null)

// The message: a file that was picked, or what was pasted.
const message = computed<Blob | string>(() => file.value ?? text.value)
const hasMessage = computed(() => (file.value ? file.value.size > 0 : text.value.trim() !== ''))

async function pick(e: Event) {
  const input = e.target as HTMLInputElement
  file.value = input.files?.[0] ?? null
  // Show what is in it, when it is not too large to look at.
  text.value = file.value && file.value.size <= 1 << 20 ? await file.value.text() : ''
}
function typed() {
  file.value = null
}

// The header of the message, its fields unfolded.
function headerFields(raw: string): [string, string][] {
  const end = raw.search(/\r?\n\r?\n/)
  const lines = (end < 0 ? raw : raw.slice(0, end)).split(/\r?\n/)
  const out: [string, string][] = []
  for (const line of lines) {
    if (/^[ \t]/.test(line) && out.length) out[out.length - 1][1] += ' ' + line.trim()
    else {
      const colon = line.indexOf(':')
      if (colon > 0) out.push([line.slice(0, colon).toLowerCase(), line.slice(colon + 1).trim()])
    }
  }
  return out
}

// fill takes the server, its HELO, the sender and the recipient from the
// header: from the topmost Received field with an address in it (which the
// last server wrote), Return-Path and Delivered-To, or the recipient in that
// Received field. Only what is still empty.
const filled = ref('')
function fill() {
  const header = headerFields(text.value)
  const found: string[] = []
  const set = (name: keyof ScanRequest, value: string | undefined, what: string) => {
    if (value && !fields.value[name]) {
      fields.value[name] = value
      found.push(what)
    }
  }
  let rcpt: string | undefined
  for (const [name, value] of header) {
    if (name !== 'received') continue
    const m = /^from\s+(\S+)\s+\((?:[^()[\]]*?\s)?\[(?:IPv6:)?([0-9a-fA-F:.]+)\]/i.exec(value)
    if (m) {
      set('ip', m[2], 'the server')
      set('helo', m[1], 'its HELO')
      rcpt = /\bfor\s+<([^<>]+)>/i.exec(value)?.[1]
      break
    }
  }
  const first = (n: string) => header.find(([name]) => name === n)?.[1]
  const addr = (v: string | undefined) => v?.match(/<([^<>]*)>/)?.[1] ?? v?.trim()
  set('from', addr(first('return-path')), 'the sender')
  set('to', addr(first('delivered-to') ?? first('x-original-to')) || rcpt, 'the recipient')
  filled.value = found.length ? `Filled in ${found.join(', ')} from the header.` : 'The header has nothing more to fill in.'
}

function failed(e: unknown): string {
  if (e instanceof ApiError && e.status === 404) return 'This Misiv server cannot scan messages yet: that comes with a newer version.'
  return (e as Error).message
}

async function scan() {
  busy.value = true
  error.value = ''
  learned.value = null
  try {
    const f = fields.value
    result.value = await spamScan(message.value, { ip: f.ip.trim(), helo: f.helo.trim(), from: f.from.trim(), to: f.to.trim() })
  } catch (e) {
    result.value = null
    error.value = failed(e)
  } finally {
    busy.value = false
  }
}

async function teach(spam: boolean) {
  busy.value = true
  error.value = ''
  try {
    const r = await spamLearn(message.value, spam)
    const kind = spam ? 'spam' : 'not spam'
    learned.value = r.learned
      ? { kind: 'ok', text: `The filter of everybody learned that this message is ${kind}.` }
      : { kind: 'info', text: `The filter of everybody knew already that this message is ${kind}.` }
  } catch (e) {
    error.value = failed(e)
  } finally {
    busy.value = false
  }
  // What it says now.
  if (!error.value) {
    const note = learned.value
    await scan()
    learned.value = note
  }
}

function clear() {
  text.value = ''
  file.value = null
  fields.value = { ip: '', helo: '', from: '', to: '' }
  result.value = null
  error.value = ''
  learned.value = null
  filled.value = ''
}

// A result as a word and a colour: text too, never colour alone.
function check(r: string): string {
  if (r === 'pass') return 'text-ok'
  if (r === 'fail' || r === 'softfail' || r === 'permerror') return 'text-bad'
  if (r === 'temperror') return 'text-warn'
  return 'text-muted-foreground'
}
const score = (s: number | null) => (s === null ? 'not judged' : s.toFixed(3))
</script>

<template>
  <div class="grid gap-6">
    <Card>
      <CardHeader>
        <CardTitle>Scan a message</CardTitle>
        <CardDescription>
          Paste a message as it came in, with all its headers (in most mail programs: show original, or view source), or pick an
          .eml file. The server judges it as it would one that comes in; nothing is delivered and nothing is noted.
        </CardDescription>
      </CardHeader>
      <CardContent class="grid gap-4">
        <FormField label="Message">
          <textarea
            v-model="text"
            rows="10"
            spellcheck="false"
            placeholder="Received: from mail.example.org ...&#10;From: ...&#10;Subject: ...&#10;&#10;..."
            class="dark:bg-input/30 border-input focus-visible:border-ring focus-visible:ring-ring/50 w-full min-w-0 rounded-lg border bg-transparent px-2.5 py-2 font-mono text-xs outline-none placeholder:text-muted-foreground focus-visible:ring-3"
            @input="typed"
          />
          <template #hint>
            <input type="file" accept=".eml,message/rfc822,text/plain" class="text-xs file:mr-2 file:rounded-md file:border file:border-border file:bg-background file:px-2 file:py-0.5" @change="pick" />
            <span v-if="file" class="ml-2">{{ file.name }}, {{ bytes(file.size) }}{{ text ? '' : ' (too large to show)' }}</span>
          </template>
        </FormField>
        <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <FormField label="Server IP" hint="Without it there is no SPF and no blocklist.">
            <Input v-model="fields.ip" placeholder="192.0.2.1" class="font-mono" />
          </FormField>
          <FormField label="HELO">
            <Input v-model="fields.helo" placeholder="mail.example.org" class="font-mono" />
          </FormField>
          <FormField label="Envelope sender" hint="MAIL FROM; empty for a bounce.">
            <Input v-model="fields.from" placeholder="ada@example.org" class="font-mono" />
          </FormField>
          <FormField label="Recipient here" hint="For its spam policy and its own filter.">
            <Input v-model="fields.to" placeholder="grace@example.com" class="font-mono" />
          </FormField>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <Button :disabled="busy || !hasMessage" @click="scan">Scan</Button>
          <Button variant="outline" :disabled="busy || !text.trim()" @click="fill">Fill in from the header</Button>
          <Button variant="ghost" :disabled="busy" @click="clear">Clear</Button>
          <span v-if="filled" class="text-xs text-muted-foreground">{{ filled }}</span>
        </div>
        <Notice v-if="error" kind="bad">{{ error }}</Notice>
      </CardContent>
    </Card>

    <Card v-if="result">
      <CardHeader>
        <CardTitle class="flex flex-wrap items-center gap-2">
          <span>Outcome</span>
          <span :class="['rounded-md px-2 py-0.5 text-sm font-medium', OUTCOME[result.outcome].cls]">{{ OUTCOME[result.outcome].name }}</span>
        </CardTitle>
        <CardDescription>
          <template v-if="result.reasons.length">{{ result.reasons.join('; ') }}</template>
          <template v-else>Nothing against it.</template>
        </CardDescription>
      </CardHeader>
      <CardContent class="grid gap-6">
        <p v-if="result.answer" class="font-mono text-xs">{{ result.answer }}</p>
        <div class="grid gap-6 lg:grid-cols-2">
          <dl class="grid grid-cols-[auto_minmax(0,1fr)] content-start gap-x-4 gap-y-1 text-sm">
            <dt class="text-muted-foreground">From</dt>
            <dd class="break-all">{{ result.author ?? '–' }}</dd>
            <dt class="text-muted-foreground">Server</dt>
            <dd class="break-all">
              <template v-if="fields.ip">
                <span class="font-mono text-xs">{{ fields.ip }}</span>
                <span v-if="result.host" class="text-muted-foreground"> {{ result.host === 'unknown' ? '(no name in DNS)' : result.host }}</span>
              </template>
              <span v-else class="text-muted-foreground">not given</span>
            </dd>
            <dt class="text-muted-foreground">SPF</dt>
            <dd class="break-all">
              <span :class="check(result.spf.result)">{{ result.spf.result }}</span>
              <span v-if="result.spf.domain" class="text-muted-foreground"> {{ result.spf.domain }}{{ result.spf.helo ? ' (HELO)' : '' }}</span>
              <div v-if="result.spf.reason" class="text-xs text-muted-foreground">{{ result.spf.reason }}</div>
            </dd>
            <dt class="text-muted-foreground">DKIM</dt>
            <dd class="break-all">
              <span v-if="!result.dkim.length" class="text-muted-foreground">none</span>
              <div v-for="(d, i) in result.dkim" :key="i">
                <span :class="check(d.result)">{{ d.result }}</span>
                <span class="text-muted-foreground"> {{ d.domain }}</span>
                <div v-if="d.reason" class="text-xs text-muted-foreground">{{ d.reason }}</div>
              </div>
            </dd>
            <dt class="text-muted-foreground">DMARC</dt>
            <dd class="break-all">
              <span :class="check(result.dmarc.result)">{{ result.dmarc.result }}</span>
              <span v-if="result.dmarc.domain" class="text-muted-foreground"> {{ result.dmarc.domain }}</span>
              <span v-if="result.dmarc.forwarded" class="text-muted-foreground"> (forwarded, ARC trusted)</span>
            </dd>
            <dt class="text-muted-foreground">ARC</dt>
            <dd class="break-all">
              <span :class="check(result.arc.result)">{{ result.arc.result }}</span>
              <div v-if="result.arc.reason" class="text-xs text-muted-foreground">{{ result.arc.reason }}</div>
            </dd>
          </dl>
          <dl class="grid grid-cols-[auto_minmax(0,1fr)] content-start gap-x-4 gap-y-1 text-sm">
            <dt class="text-muted-foreground">Blocklists</dt>
            <dd class="break-all">
              <span v-if="!fields.ip" class="text-muted-foreground">not asked without a server IP</span>
              <span v-else-if="!result.servers.length" class="text-ok">on none</span>
              <div v-for="l in result.servers" :key="l.list">
                <span :class="l.refuse ? 'text-bad' : 'text-warn'">{{ l.list }}</span>
                <span class="text-muted-foreground"> {{ l.refuse ? 'refuses' : 'to Junk' }}</span>
                <div v-if="l.reason" class="text-xs text-muted-foreground">{{ l.reason }}</div>
              </div>
            </dd>
            <dt class="text-muted-foreground">Young domain</dt>
            <dd class="break-all">
              <span v-if="result.young" class="text-warn">{{ result.young }}</span>
              <span v-else class="text-muted-foreground">no</span>
            </dd>
            <dt class="text-muted-foreground">Other filter</dt>
            <dd class="break-words">{{ result.filter ?? '–' }}</dd>
            <dt class="text-muted-foreground">Filter of everybody</dt>
            <dd>
              <template v-if="result.shared.judged">
                <span class="tabular-nums" :class="(result.shared.score ?? 0) >= result.shared.limit ? 'text-warn' : 'text-ok'">{{ score(result.shared.score) }}</span>
                <span class="text-muted-foreground"> spam from {{ result.shared.limit.toFixed(2) }}</span>
              </template>
              <span v-else class="text-muted-foreground">not enough learned yet</span>
              <div class="text-xs text-muted-foreground">learned from {{ result.shared.spam }} spam and {{ result.shared.ham }} other messages</div>
            </dd>
            <dt class="text-muted-foreground">Own filter</dt>
            <dd>
              <span v-if="!fields.to" class="text-muted-foreground">no recipient given</span>
              <span v-else class="tabular-nums">{{ score(result.own) }}</span>
            </dd>
          </dl>
        </div>
        <div class="grid gap-3 border-t pt-4">
          <p class="text-sm text-muted-foreground">
            Teach the filter of everybody what this message is, as when somebody moves a message to Junk or out of it.
          </p>
          <div class="flex flex-wrap gap-2">
            <Button variant="outline" :disabled="busy" @click="teach(true)">Teach: spam</Button>
            <Button variant="outline" :disabled="busy" @click="teach(false)">Teach: not spam</Button>
          </div>
          <Notice v-if="learned" :kind="learned.kind">{{ learned.text }}</Notice>
        </div>
      </CardContent>
    </Card>
  </div>
</template>
