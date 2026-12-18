<script setup lang="ts">
import { computed } from 'vue'
import type { Counts } from './api'
import { describe, isBytes, panels, type PanelRow } from './counters'
import { bytes, count, percent } from './format'

// The counters by subject, each panel a list: a row with its figure, and
// under it its parts or reasons, each with a bar of its share of that row
// (one hue, on a track of the same hue). The panels in skip are shown
// elsewhere. The name of a counter shows on hover; every counter by name
// is in the table under it.

const props = defineProps<{ totals: Counts; skip: string[] }>()

const all = computed(() => panels(props.totals))
const shown = computed(() => all.value.panels.filter((p) => !props.skip.includes(p.title)))

const figure = (r: PanelRow) => (r.bytes ? bytes(r.value) : count(r.value))
const share = (r: PanelRow) => `${Math.max(1, Math.round((r.share ?? 0) * 100))}%`

const other = computed(() =>
  all.value.other.map((name) => ({ name, text: describe(name), value: isBytes(name) ? bytes(props.totals[name]) : count(props.totals[name]) })),
)
</script>

<template>
  <div class="grid items-start gap-3 md:grid-cols-2 2xl:grid-cols-3">
    <template v-for="p in shown" :key="p.title">
      <section class="rounded-lg border bg-card p-4">
        <h3 class="mb-3 text-sm font-medium">{{ p.title }}</h3>
        <dl class="grid grid-cols-[minmax(0,1fr)_4rem_auto] items-center gap-x-3 gap-y-1.5 text-sm">
          <template v-for="(r, j) in p.rows" :key="r.key">
            <dt class="col-span-2" :class="{ 'pt-2': j }" :title="r.key">{{ r.label }}</dt>
            <dd class="text-right font-semibold tabular-nums" :class="{ 'pt-2': j }">{{ figure(r) }}</dd>
            <template v-for="part in r.parts" :key="part.key">
              <dt class="truncate pl-3 text-xs text-muted-foreground" :title="part.key">{{ part.label }}</dt>
              <dd class="h-1.5 rounded-full bg-[color-mix(in_oklab,var(--series-1)_18%,transparent)]" :title="`${part.label}: ${percent(part.value, r.value)} of ${r.label.toLowerCase()}`">
                <span class="block h-full rounded-full bg-[var(--series-1)]" :style="{ width: share(part) }" />
              </dd>
              <dd class="text-right text-xs tabular-nums text-muted-foreground">
                {{ figure(part) }} <span class="inline-block w-10 text-right">{{ percent(part.value, r.value) }}</span>
              </dd>
            </template>
          </template>
        </dl>
      </section>
    </template>

    <section v-if="other.length" class="rounded-lg border bg-card p-4">
      <h3 class="mb-3 text-sm font-medium">Other</h3>
      <dl class="grid grid-cols-[minmax(0,1fr)_auto] gap-x-3 gap-y-1.5 text-sm">
        <template v-for="o in other" :key="o.name">
          <dt :title="o.name">{{ o.text }}</dt>
          <dd class="text-right font-semibold tabular-nums">{{ o.value }}</dd>
        </template>
      </dl>
    </section>
  </div>
</template>
