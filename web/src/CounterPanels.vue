<script setup lang="ts">
import { computed } from 'vue'
import type { Counts } from './api'
import { describe, isBytes, panels, type Check, type PanelRow } from './counters'
import { bytes, count, percent } from './format'

// The counters by subject, each panel a list: a row with its figure, and
// under it its parts or reasons, each with a bar of its share of that row
// (one hue, on a track of the same hue). The checks of incoming mail get
// a bar each, split in what they said. The name of a counter shows on
// hover; every counter by name is in the table under it.

const props = defineProps<{ totals: Counts }>()

const view = computed(() => panels(props.totals))

const figure = (r: PanelRow) => (r.bytes ? bytes(r.value) : count(r.value))
const share = (r: PanelRow) => `${Math.max(1, Math.round((r.share ?? 0) * 100))}%`

const TONES = { ok: 'var(--ok)', bad: 'var(--bad)', warn: 'var(--warn)', none: 'var(--border-strong)' }
const said = (c: Check) => c.parts.map((p) => `${p.result} ${count(p.value)}`).join(', ')

const other = computed(() =>
  view.value.other.map((name) => ({ name, text: describe(name), value: isBytes(name) ? bytes(props.totals[name]) : count(props.totals[name]) })),
)
</script>

<template>
  <div class="grid items-start gap-3 md:grid-cols-2 2xl:grid-cols-3">
    <template v-for="(p, i) in view.panels" :key="p.title">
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

      <section v-if="i === 0 && view.checks.length" class="rounded-lg border bg-card p-4">
        <h3 class="mb-3 text-sm font-medium">Checks of incoming mail</h3>
        <div class="grid gap-3">
          <div v-for="c in view.checks" :key="c.name">
            <div class="mb-1 flex items-baseline justify-between text-sm">
              <span>{{ c.name }}</span>
              <span class="tabular-nums text-muted-foreground">{{ count(c.total) }}</span>
            </div>
            <div class="flex h-2 gap-[2px] overflow-hidden rounded-full" role="img" :aria-label="`${c.name}: ${said(c)}`">
              <span
                v-for="part in c.parts"
                :key="part.result"
                class="h-full"
                :style="{ flexGrow: part.value, flexBasis: 0, background: TONES[part.tone] }"
                :title="`${c.name} ${part.result}: ${count(part.value)} (${percent(part.value, c.total)})`"
              />
            </div>
            <div class="mt-1 flex flex-wrap gap-x-3 text-xs text-muted-foreground">
              <span v-for="part in c.parts" :key="part.result" class="inline-flex items-center gap-1" :title="`in.${c.name.toLowerCase()}.${part.result}`">
                <span class="size-2 rounded-full" :style="{ background: TONES[part.tone] }" />
                {{ part.result }} <span class="tabular-nums">{{ count(part.value) }}</span>
              </span>
            </div>
          </div>
        </div>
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
