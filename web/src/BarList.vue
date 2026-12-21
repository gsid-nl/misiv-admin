<script setup lang="ts">
import { count, percent } from './format'

// Rows with a bar each: how many of all accounts used it, and how often
// they logged in with it. An account can be in more than one row, so the
// shares add up to more than 100%.

export interface Bar {
  key: string
  name: string
  note?: string // smaller, after the name
  accounts: number
  logins: number
}

defineProps<{ title: string; bars: Bar[]; of: number; empty?: string }>()
</script>

<template>
  <div class="min-w-0">
    <h4 class="mb-2 text-sm font-medium">{{ title }}</h4>
    <p v-if="!bars.length" class="text-sm text-muted-foreground">{{ empty ?? 'Nothing in this time.' }}</p>
    <ul v-else class="grid gap-1.5 text-sm">
      <li v-for="b in bars" :key="b.key" class="grid grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-x-3">
        <div class="min-w-0">
          <div class="truncate" :title="b.name + (b.note ? ` ${b.note}` : '')">
            {{ b.name }}<span v-if="b.note" class="ml-1 text-xs text-muted-foreground">{{ b.note }}</span>
          </div>
          <div class="mt-0.5 h-1.5 rounded-full bg-muted">
            <div class="h-1.5 rounded-full bg-primary" :style="{ width: of ? `${Math.max(1, (b.accounts / of) * 100)}%` : '0' }" />
          </div>
        </div>
        <span class="text-right font-semibold tabular-nums" :title="`${count(b.accounts)} of ${count(of)} accounts`">
          {{ count(b.accounts) }} <span class="text-xs font-normal text-muted-foreground">{{ percent(b.accounts, of) }}</span>
        </span>
        <span class="w-20 text-right text-xs tabular-nums text-muted-foreground" title="Logins">{{ count(b.logins) }}×</span>
      </li>
    </ul>
  </div>
</template>
