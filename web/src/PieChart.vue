<script setup lang="ts">
import { computed, ref } from 'vue'
import { count, percent } from './format'

// A whole in slices, with the figures beside it: a swatch, the name, the
// number and the share. A line of the surface between the slices; the
// slice under the pointer and its line light up together.

export interface Slice {
  name: string
  value: number
  color: string // a CSS colour
  key?: string // the counters, for a title
}

const props = withDefaults(defineProps<{ label: string; slices: Slice[]; size?: number }>(), { size: 128 })

const shown = computed(() => props.slices.filter((s) => s.value > 0))
const total = computed(() => shown.value.reduce((a, s) => a + s.value, 0))
const at = ref<string | null>(null)

const arcs = computed(() => {
  const r = props.size / 2
  const point = (a: number) => `${(r + r * Math.sin(a)).toFixed(2)},${(r - r * Math.cos(a)).toFixed(2)}`
  let a = 0
  return shown.value.map((s) => {
    const sweep = (s.value / total.value) * 2 * Math.PI
    const from = a
    a += sweep
    const d =
      shown.value.length === 1
        ? `M${r},0A${r},${r} 0 1 1 ${r - 0.01},0Z`
        : `M${r},${r}L${point(from)}A${r},${r} 0 ${sweep > Math.PI ? 1 : 0} 1 ${point(a)}Z`
    return { ...s, d }
  })
})

const summary = computed(() => `${props.label}: ${shown.value.map((s) => `${s.name} ${count(s.value)}`).join(', ')}`)
</script>

<template>
  <figure class="m-0 flex flex-wrap items-center gap-6">
    <svg :width="size" :height="size" class="shrink-0" role="img" :aria-label="summary">
      <path
        v-for="s in arcs"
        :key="s.name"
        :d="s.d"
        :fill="s.color"
        class="stroke-card stroke-2 transition-opacity"
        :class="{ 'opacity-40': at && at !== s.name }"
        @pointerenter="at = s.name"
        @pointerleave="at = null"
      >
        <title>{{ s.name }}: {{ count(s.value) }} ({{ percent(s.value, total) }})</title>
      </path>
    </svg>
    <figcaption class="grid min-w-48 flex-1 grid-cols-[auto_minmax(0,1fr)_auto_auto] items-center gap-x-2 gap-y-1 text-sm">
      <template v-for="s in shown" :key="s.name">
        <span class="size-2.5 rounded-sm" :style="{ background: s.color }" />
        <span :title="s.key" :class="{ 'font-medium': at === s.name }" @pointerenter="at = s.name" @pointerleave="at = null">{{ s.name }}</span>
        <span class="text-right font-semibold tabular-nums">{{ count(s.value) }}</span>
        <span class="w-10 text-right text-xs tabular-nums text-muted-foreground">{{ percent(s.value, total) }}</span>
      </template>
      <slot />
    </figcaption>
  </figure>
</template>
