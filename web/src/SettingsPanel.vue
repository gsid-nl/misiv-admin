<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { RefreshCw } from '@lucide/vue'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import Notice from './components/Notice.vue'
import { ApiError, spamSettings, type SpamSettings } from './api'
import { bytes, count, percent } from './format'

// The settings for spam as the server goes by them now, and what its filters
// learned. Only to look at: they are changed in the settings of the server
// (/etc/misiv-server/misiv-server.conf), and count after systemctl reload.

const settings = ref<SpamSettings | null>(null)
const error = ref('')
const busy = ref(false)

async function load() {
  busy.value = true
  try {
    settings.value = await spamSettings()
    error.value = ''
  } catch (e) {
    error.value =
      e instanceof ApiError && e.status === 404 ? 'This Misiv server does not show its settings yet: that comes with a newer version.' : (e as Error).message
  } finally {
    busy.value = false
  }
}
onMounted(load)

const ATTACHMENTS: Record<SpamSettings['attachments'], string> = {
  refuse: 'refused',
  junk: 'to Junk',
  accept: 'accepted',
}
const days = (n: number, what: string) => (n ? `${what} ${count(n)} days` : 'not looked at')
const list = (l: string[]) => (l.length ? l.join(', ') : 'none')
</script>

<template>
  <div class="grid gap-6">
    <div class="flex items-center justify-between gap-4">
      <p class="text-sm text-muted-foreground">
        As the server goes by them now. They are changed in its settings file, and count after
        <code class="font-mono text-xs">systemctl reload misiv-server</code>, or a restart for those marked so.
      </p>
      <Button variant="ghost" size="icon-sm" :disabled="busy" aria-label="Read again" @click="load"><RefreshCw /></Button>
    </div>
    <Notice v-if="error" kind="bad">{{ error }}</Notice>

    <template v-if="settings">
      <div class="grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>Filter of everybody</CardTitle>
            <CardDescription>Learns from what all accounts teach theirs, and helps those that taught theirs too little.</CardDescription>
          </CardHeader>
          <CardContent>
            <dl class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-sm">
              <dt class="text-muted-foreground">Judges</dt>
              <dd :class="settings.shared.judges ? 'text-ok' : 'text-warn'">
                {{ settings.shared.judges ? 'yes' : 'not yet' }}
              </dd>
              <dt class="text-muted-foreground">Learned</dt>
              <dd>{{ count(settings.shared.learned.spam) }} spam, {{ count(settings.shared.learned.ham) }} other messages</dd>
              <dt class="text-muted-foreground">Needs</dt>
              <dd>{{ count(settings.shared.needs.spam) }} spam and {{ count(settings.shared.needs.ham) }} other messages</dd>
              <dt class="text-muted-foreground">Taught by</dt>
              <dd>{{ count(settings.shared.sharing) }} accounts</dd>
              <dt class="text-muted-foreground">Remembers</dt>
              <dd>{{ count(settings.shared.most) }} of each; after that what it learned counts for half</dd>
            </dl>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>Own filters</CardTitle>
            <CardDescription>Each account teaches its own by moving mail to Junk and out of it.</CardDescription>
          </CardHeader>
          <CardContent>
            <dl class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-sm">
              <dt class="text-muted-foreground">Accounts</dt>
              <dd>{{ count(settings.own.accounts) }}</dd>
              <dt class="text-muted-foreground">Taught theirs</dt>
              <dd>{{ count(settings.own.taught) }} ({{ percent(settings.own.taught, settings.own.accounts) }})</dd>
              <dt class="text-muted-foreground">Judging</dt>
              <dd>{{ count(settings.own.judging) }} ({{ percent(settings.own.judging, settings.own.accounts) }})</dd>
              <dt class="text-muted-foreground">Needs</dt>
              <dd>{{ count(settings.own.needs.spam) }} spam and {{ count(settings.own.needs.ham) }} other messages</dd>
              <dt class="text-muted-foreground">Spam from</dt>
              <dd>
                a score of {{ settings.scores.spam.toFixed(2) }}, or {{ settings.scores.sure.toFixed(2) }} when an account taught
                its own too little; {{ settings.scores.young.toFixed(2) }} less for a young domain
              </dd>
            </dl>
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>Settings</CardTitle>
        </CardHeader>
        <CardContent>
          <dl class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-6 gap-y-2 text-sm">
            <dt class="text-muted-foreground">Blocklists that refuse<div class="font-mono text-xs">MISIV_BLOCKLISTS</div></dt>
            <dd class="break-all">{{ list(settings.blocklists) }}</dd>
            <dt class="text-muted-foreground">Blocklists for Junk<div class="font-mono text-xs">MISIV_JUNK_BLOCKLISTS</div></dt>
            <dd class="break-all">{{ list(settings.junkBlocklists) }}</dd>
            <dt class="text-muted-foreground">Domain blocklists<div class="font-mono text-xs">MISIV_DOMAIN_BLOCKLISTS</div></dt>
            <dd class="break-all">{{ list(settings.domainBlocklists) }}<span class="text-muted-foreground"> (a domain in a message: to Junk)</span></dd>
            <dt class="text-muted-foreground">New domains<div class="font-mono text-xs">MISIV_NEW_DOMAIN_DAYS</div></dt>
            <dd>{{ days(settings.newDomainDays, 'to Junk when registered fewer than') }}</dd>
            <dt class="text-muted-foreground">Young domains<div class="font-mono text-xs">MISIV_YOUNG_DOMAIN_DAYS</div></dt>
            <dd>{{ days(settings.youngDomainDays, 'the filters need less when registered fewer than') }}</dd>
            <dt class="text-muted-foreground">Other filter<div class="font-mono text-xs">MISIV_FILTER_URL (restart)</div></dt>
            <dd class="break-all font-mono text-xs">{{ settings.filter ?? 'none' }}</dd>
            <dt class="text-muted-foreground">ClamAV<div class="font-mono text-xs">MISIV_CLAMD</div></dt>
            <dd class="break-all font-mono text-xs">{{ settings.clamd ?? 'none' }}</dd>
            <dt class="text-muted-foreground">Harmful attachments<div class="font-mono text-xs">MISIV_ATTACHMENTS</div></dt>
            <dd>{{ ATTACHMENTS[settings.attachments] ?? settings.attachments }}</dd>
            <dt class="text-muted-foreground">Recipients per hour<div class="font-mono text-xs">MISIV_RECIPIENTS_PER_HOUR</div></dt>
            <dd>{{ settings.recipientsPerHour ? `${count(settings.recipientsPerHour)} per account, unless it has its own` : 'no limit' }}</dd>
            <dt class="text-muted-foreground">Largest message<div class="font-mono text-xs">MISIV_MAX_MESSAGE_MB (restart)</div></dt>
            <dd>{{ bytes(settings.maxMessageBytes) }}</dd>
            <dt class="text-muted-foreground">Spam history<div class="font-mono text-xs">MISIV_SPAM_HISTORY_DAYS (restart)</div></dt>
            <dd>{{ settings.historyDays ? `kept ${count(settings.historyDays)} days` : 'not kept' }}</dd>
            <dt class="text-muted-foreground">Trusted ARC sealers<div class="font-mono text-xs">MISIV_TRUSTED_ARC_SEALERS</div></dt>
            <dd class="break-all">{{ list(settings.trustedArcSealers) }}</dd>
            <dt class="text-muted-foreground">Trusted networks<div class="font-mono text-xs">MISIV_TRUSTED_NETWORKS</div></dt>
            <dd class="break-all font-mono text-xs">{{ list(settings.trustedNetworks) }}</dd>
          </dl>
        </CardContent>
      </Card>
    </template>
  </div>
</template>
