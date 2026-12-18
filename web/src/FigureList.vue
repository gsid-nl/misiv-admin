<script setup lang="ts">
import type { PanelRow } from './counters'
import { bytes, count, percent } from './format'

// Figures under a chart: a row per counter, its parts or reasons under it
// with their share. The name of the counter shows on hover.

defineProps<{ title: string; rows: PanelRow[] }>()

const figure = (r: PanelRow) => (r.bytes ? bytes(r.value) : count(r.value))
</script>

<template>
  <div class="min-w-0">
    <h4 class="mb-1 text-xs font-medium text-muted-foreground">{{ title }}</h4>
    <dl class="grid grid-cols-[minmax(0,1fr)_auto_auto] gap-x-3 gap-y-0.5 text-sm">
      <template v-for="r in rows" :key="r.key">
        <dt :title="r.key">{{ r.label }}</dt>
        <dd class="text-right font-semibold tabular-nums">{{ figure(r) }}</dd>
        <dd />
        <template v-for="p in r.parts" :key="p.key">
          <dt class="truncate pl-3 text-xs text-muted-foreground" :title="p.key">{{ p.label }}</dt>
          <dd class="text-right text-xs tabular-nums text-muted-foreground">{{ figure(p) }}</dd>
          <dd class="w-10 text-right text-xs tabular-nums text-muted-foreground">{{ percent(p.value, r.value) }}</dd>
        </template>
      </template>
    </dl>
  </div>
</template>
