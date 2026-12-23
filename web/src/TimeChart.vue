<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

// Figures over time, one line per series on one scale; a gap where a value
// is unknown. A legend names the series and each line has its name at its
// end; a crosshair with a tooltip follows the pointer (and the arrow keys
// once focused). Colours come from --series-N, validated for both themes.
// With stacked, the series are bars on top of each other, the first at the
// bottom, with a gap of the surface between them. The figures are also in
// the table under the charts.

export interface Series {
  name: string
  color: string // a CSS colour, such as var(--series-1)
  values: (number | null)[]
}

const props = withDefaults(
  defineProps<{
    label: string
    times: number[] // unix seconds, one per value
    series: Series[]
    days?: boolean // a point is a day, not a few minutes
    height?: number
    format?: (v: number) => string // how a value reads; whole numbers when left out
    total?: boolean // the values add up, so the summary for screen readers gives the total
    stacked?: boolean
    max?: number // the top of the scale, for charts side by side that share it
    legend?: boolean // false when one legend above serves several charts
  }>(),
  { days: false, height: 140, format: undefined, total: true, stacked: false, max: undefined, legend: true },
)

const box = ref<HTMLElement | null>(null)
const width = ref(480)
let observer: ResizeObserver | undefined
onMounted(() => {
  observer = new ResizeObserver(([e]) => (width.value = Math.max(240, e.contentRect.width)))
  observer.observe(box.value!)
})
onBeforeUnmount(() => observer?.disconnect())

const n = computed(() => props.times.length)
const M = computed(() => ({ top: 8, right: props.stacked ? 8 : endWidth.value, bottom: 22, left: 48 }))

const fmt = new Intl.NumberFormat()
const format = (v: number) => (props.format ? props.format(v) : fmt.format(Math.round(v)))

// A round top for the scale, so the ticks are whole numbers.
function nice(v: number): number {
  if (v <= 2) return 2
  const mag = 10 ** Math.floor(Math.log10(v))
  const f = v / mag
  return (f <= 1 ? 1 : f <= 2 ? 2 : f <= 5 ? 5 : 10) * mag
}

// The highest value, or the highest stack.
const highest = computed(() => {
  let m = 0
  if (props.stacked) {
    for (let i = 0; i < n.value; i++) m = Math.max(m, props.series.reduce((a, s) => a + (s.values[i] ?? 0), 0))
  } else {
    for (const s of props.series) for (const v of s.values) if (v != null && v > m) m = v
  }
  return m
})
const top = computed(() => nice((props.max ?? highest.value) * 1.1))
const ticks = computed(() => (Number.isInteger(top.value / 2) ? [0, top.value / 2, top.value] : [0, top.value]))

// Room on the right for the names at the line ends.
const endWidth = computed(() => 16 + Math.max(0, ...props.series.map((s) => s.name.length)) * 6.6)

const t0 = computed(() => props.times[0] ?? 0)
const t1 = computed(() => props.times[n.value - 1] ?? 1)
// A bar stands in the middle of its slot; a line point at its time.
const slot = computed(() => (width.value - M.value.left - M.value.right) / Math.max(1, n.value))
const x = (i: number) => {
  if (props.stacked) return M.value.left + slot.value * (i + 0.5)
  const span = Math.max(1, t1.value - t0.value)
  return M.value.left + ((props.times[i] - t0.value) / span) * (width.value - M.value.left - M.value.right)
}
const y = (v: number) => M.value.top + props.height * (1 - Math.min(v, top.value) / top.value)
const base = computed(() => M.value.top + props.height)

// Each line is drawn in runs between the gaps; a lone value is a dot.
const lines = computed(() =>
  props.series.map((s) => {
    let d = ''
    const dots: number[] = []
    s.values.forEach((v, i) => {
      if (v == null) return
      const first = i === 0 || s.values[i - 1] == null
      const last = i === s.values.length - 1 || s.values[i + 1] == null
      if (first && last) dots.push(i)
      d += `${first ? 'M' : 'L'}${x(i).toFixed(1)},${y(v).toFixed(1)}`
    })
    return { name: s.name, color: s.color, d, dots: dots.map((i) => ({ i, cx: x(i), cy: y(s.values[i]!) })) }
  }),
)

// The stacked bars: a block per series per slot, 2px of surface between
// blocks and between bars where they are wide enough, the top one rounded.
const bars = computed(() => {
  if (!props.stacked) return []
  const s = slot.value
  const w = Math.max(1, s - (s > 6 ? 2 : s > 3 ? 1 : 0))
  const r = Math.min(3, w / 2)
  const out: { key: string; color: string; d: string }[] = []
  for (let i = 0; i < n.value; i++) {
    const left = x(i) - w / 2
    const blocks = props.series.map((ser) => ({ color: ser.color, v: ser.values[i] ?? 0 })).filter((b) => b.v > 0)
    let acc = 0
    blocks.forEach((b, j) => {
      const bottom = y(acc) - (j > 0 && y(acc) - y(acc + b.v) > 4 ? 2 : 0)
      acc += b.v
      const topY = y(acc)
      const h = Math.max(0.5, bottom - topY)
      const rr = j === blocks.length - 1 ? Math.min(r, h) : 0
      const d = `M${left},${bottom}V${topY + rr}Q${left},${topY} ${left + rr},${topY}H${left + w - rr}Q${left + w},${topY} ${left + w},${topY + rr}V${bottom}Z`
      out.push({ key: `${i}-${j}`, color: b.color, d })
    })
  }
  return out
})

const lastKnown = (vals: (number | null)[]) => {
  for (let i = vals.length - 1; i >= 0; i--) if (vals[i] != null) return vals[i]!
  return null
}

// The name of each series at the end of its line, pushed apart so they
// never overlap.
const ends = computed(() => {
  if (n.value < 2 || props.stacked) return []
  const gap = 13
  const list = props.series
    .map((s) => ({ name: s.name, color: s.color, y: y(lastKnown(s.values) ?? 0) }))
    .sort((a, b) => a.y - b.y)
  for (let i = 1; i < list.length; i++) if (list[i].y - list[i - 1].y < gap) list[i].y = list[i - 1].y + gap
  const over = list.length ? list[list.length - 1].y - base.value : 0
  if (over > 0) for (const e of list) e.y -= over
  return list
})

const dateOnly = (t: number) => new Date(t * 1000).toLocaleDateString([], { day: 'numeric', month: 'short', timeZone: 'UTC' })
const clock = (t: number) => new Date(t * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
// Over more than a day and a half, a time needs its day.
const dayClock = (t: number) => new Date(t * 1000).toLocaleString([], { weekday: 'short', hour: '2-digit', minute: '2-digit' })
const long = computed(() => n.value > 1 && props.times[n.value - 1] - props.times[0] > 36 * 3600)
const tick = (t: number) => (props.days ? dateOnly(t) : long.value ? dayClock(t) : clock(t))
const xLabels = computed(() => {
  if (n.value < 2) return []
  const mid = Math.floor((n.value - 1) / 2)
  return [
    { i: 0, text: tick(props.times[0]), anchor: 'start' },
    { i: mid, text: tick(props.times[mid]), anchor: 'middle' },
    { i: n.value - 1, text: tick(props.times[n.value - 1]), anchor: 'end' },
  ]
})

// The crosshair: the point under the pointer, or picked with the keys.
const at = ref<number | null>(null)
function nearest(px: number): number {
  let best = 0
  let dist = Infinity
  for (let i = 0; i < n.value; i++) {
    const d = Math.abs(x(i) - px)
    if (d < dist) [best, dist] = [i, d]
  }
  return best
}
function move(e: PointerEvent) {
  const r = box.value!.getBoundingClientRect()
  at.value = n.value ? nearest(e.clientX - r.left) : null
}
function key(e: KeyboardEvent) {
  if (!n.value) return
  const step = e.shiftKey ? 10 : 1
  if (e.key === 'ArrowLeft') at.value = Math.max(0, (at.value ?? n.value - 1) - step)
  else if (e.key === 'ArrowRight') at.value = Math.min(n.value - 1, (at.value ?? n.value - 1) + step)
  else if (e.key === 'Home') at.value = 0
  else if (e.key === 'End') at.value = n.value - 1
  else if (e.key === 'Escape') at.value = null
  else return
  e.preventDefault()
}
const tip = computed(() => {
  if (at.value == null) return null
  const i = at.value
  const left = x(i)
  const t = new Date(props.times[i] * 1000)
  return {
    i,
    left,
    flip: left > width.value / 2,
    time: props.days ? t.toLocaleDateString([], { weekday: 'short', day: 'numeric', month: 'short', timeZone: 'UTC' }) : t.toLocaleString([], { weekday: 'short', hour: '2-digit', minute: '2-digit' }),
    rows: props.series.map((s) => {
      const v = s.values[i]
      return { name: s.name, color: s.color, value: v == null ? '–' : format(v), y: v == null || props.stacked ? null : y(v) }
    }),
    total: props.stacked ? format(props.series.reduce((a, s) => a + (s.values[i] ?? 0), 0)) : null,
  }
})

const summary = computed(() => {
  if (props.total) {
    const totals = props.series.map((s) => `${s.name} ${format(s.values.reduce<number>((a, b) => a + (b ?? 0), 0))}`)
    return `${props.label}, in total: ${totals.join(', ')}`
  }
  const latest = props.series.map((s) => {
    const v = lastKnown(s.values)
    return `${s.name} ${v == null ? 'unknown' : format(v)}`
  })
  return `${props.label}, the latest: ${latest.join(', ')}`
})
</script>

<template>
  <figure ref="box" class="m-0 min-w-0">
    <figcaption class="mb-1 text-sm font-medium">{{ label }}</figcaption>
    <ul v-if="legend && series.length > 1" class="mb-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
      <li v-for="s in series" :key="s.name" class="flex items-center gap-1.5">
        <span :class="stacked ? 'size-2.5 rounded-sm' : 'h-0.5 w-3 rounded-full'" :style="{ background: s.color }" />{{ s.name }}
      </li>
    </ul>
    <p v-if="n < 2" class="text-sm text-muted-foreground">Nothing counted yet in this time.</p>
    <div
      v-else
      class="relative rounded-sm outline-offset-2 focus-visible:outline-2 focus-visible:outline-ring"
      tabindex="0"
      :aria-label="`${summary}. Arrow keys move through time.`"
      @pointermove="move"
      @pointerleave="at = null"
      @blur="at = null"
      @keydown="key"
    >
      <svg :width="width" :height="height + M.top + M.bottom" class="block overflow-visible" role="img" :aria-label="summary">
        <g class="stroke-border [shape-rendering:crispEdges]">
          <line v-for="t in ticks" :key="t" :x1="M.left" :x2="width - M.right" :y1="y(t)" :y2="y(t)" />
        </g>
        <g class="fill-muted-foreground text-[0.72rem] tabular-nums">
          <text v-for="t in ticks" :key="t" :x="M.left - 8" :y="y(t)" text-anchor="end" dominant-baseline="middle">{{ format(t) }}</text>
          <text v-for="l in xLabels" :key="l.i" :x="x(l.i)" :y="base + 16" :text-anchor="l.anchor">{{ l.text }}</text>
        </g>
        <rect v-if="tip && stacked" class="fill-muted-foreground/15" :x="tip.left - slot / 2" :y="M.top" :width="slot" :height="height" />
        <path v-for="b in bars" :key="b.key" :d="b.d" :fill="b.color" />
        <g v-for="l in stacked ? [] : lines" :key="l.name">
          <path :d="l.d" fill="none" :stroke="l.color" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />
          <circle v-for="p in l.dots" :key="p.i" :cx="p.cx" :cy="p.cy" r="2.5" :fill="l.color" />
        </g>
        <g class="fill-foreground text-[0.72rem]">
          <text v-for="e in ends" :key="e.name" :x="width - M.right + 8" :y="e.y" dominant-baseline="middle">{{ e.name }}</text>
        </g>
        <g v-if="tip && !stacked">
          <line class="stroke-muted-foreground/50 [shape-rendering:crispEdges]" :x1="tip.left" :x2="tip.left" :y1="M.top" :y2="base" />
          <template v-for="r in tip.rows" :key="r.name">
            <circle v-if="r.y != null" :cx="tip.left" :cy="r.y" r="4" :fill="r.color" class="stroke-card stroke-2" />
          </template>
        </g>
      </svg>
      <div
        v-if="tip"
        :class="[
          'pointer-events-none absolute top-0 z-10 ml-3 min-w-36 rounded-md border bg-popover px-2.5 py-1.5 text-xs text-popover-foreground shadow-md',
          { '-translate-x-[calc(100%+24px)]': tip.flip },
        ]"
        :style="{ left: `${tip.left}px` }"
      >
        <div class="text-muted-foreground">{{ tip.time }}<template v-if="tip.total != null">: {{ tip.total }}</template></div>
        <div v-for="r in stacked ? [...tip.rows].reverse() : tip.rows" :key="r.name" class="flex items-center gap-1.5 whitespace-nowrap tabular-nums">
          <span :class="stacked ? 'size-2.5 rounded-sm' : 'h-0.5 w-3 rounded-full'" :style="{ background: r.color }" />
          <strong>{{ r.value }}</strong>
          <span class="text-muted-foreground">{{ r.name }}</span>
        </div>
      </div>
    </div>
  </figure>
</template>
