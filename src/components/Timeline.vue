<script setup lang="ts">
import { computed, ref } from 'vue'
import type { Segment } from '../api'
import { segEnd } from '../store'

export interface Track {
  id: string
  name: string
  segments: Segment[]
}

// The playhead is fixed in the centre; the recordings move underneath it.
// Normally a drag scrubs through time. While marking, a drag sets the export range instead.
const props = defineProps<{
  tracks: Track[]
  center: number
  span: number
  range: { from: number; to: number } | null
  marking: boolean
  highlight: string | null
  max: number
}>()

const emit = defineEmits<{
  seek: [t: number]
  zoom: [span: number]
  'update:range': [r: { from: number; to: number } | null]
  hover: [id: string | null]
}>()

const MIN = 60_000
const DAY = 24 * 60 * MIN
const el = ref<HTMLElement>()
const from = computed(() => props.center - props.span / 2)
const pct = (t: number) => ((t - from.value) / props.span) * 100

function visible(track: Track) {
  const to = from.value + props.span
  return track.segments
    .filter((s) => segEnd(s) > from.value && s.start < to)
    .map((s) => {
      const l = Math.max(0, pct(s.start))
      const r = Math.min(100, pct(segEnd(s)))
      return { left: l + '%', width: `max(2px, ${r - l}%)`, kind: s.kind }
    })
}

// Tick labels sit at fixed clock positions and slide with the recordings.
const ticks = computed(() => {
  const steps = [MIN, 5 * MIN, 15 * MIN, 30 * MIN, 60 * MIN, 2 * 60 * MIN, 4 * 60 * MIN, 12 * 60 * MIN, DAY, 2 * DAY, 7 * DAY]
  const step = steps.find((s) => props.span / s <= 7) ?? 7 * DAY
  const p = (v: number) => String(v).padStart(2, '0')
  const offset = new Date(props.center).getTimezoneOffset() * MIN
  const first = Math.ceil((from.value - offset) / step) * step + offset
  const out: { left: string; label: string }[] = []
  for (let t = first; t < from.value + props.span; t += step) {
    const d = new Date(t)
    out.push({
      left: pct(t) + '%',
      label: step >= DAY ? `${d.getDate()} ${d.toLocaleString('en', { month: 'short' })}` : `${p(d.getHours())}:${p(d.getMinutes())}`,
    })
  }
  return out
})

function timeAt(clientX: number) {
  const r = el.value!.getBoundingClientRect()
  return from.value + ((clientX - r.left) / r.width) * props.span
}

let downX = 0
let downT = 0
let downCenter = 0
let moved = false
let edge: 'from' | 'to' | 'new' = 'new'
const dragging = ref(false)

function onDown(e: PointerEvent) {
  if (e.button !== 0) return
  downX = e.clientX
  downT = timeAt(e.clientX)
  downCenter = props.center
  moved = false
  edge = 'new'
  if (props.marking && props.range) {
    const w = el.value!.getBoundingClientRect().width
    const px = (t: number) => Math.abs(((t - downT) / props.span) * w)
    if (px(props.range.from) < 12) edge = 'from'
    else if (px(props.range.to) < 12) edge = 'to'
  }
  dragging.value = true
  el.value!.setPointerCapture(e.pointerId)
}

function onMove(e: PointerEvent) {
  if (!dragging.value) return
  if (!moved && Math.abs(e.clientX - downX) < 5) return
  moved = true
  if (!props.marking) {
    const w = el.value!.getBoundingClientRect().width
    emit('seek', Math.min(props.max, downCenter - ((e.clientX - downX) / w) * props.span))
    return
  }
  const t = Math.min(timeAt(e.clientX), props.max)
  const a = edge === 'from' ? props.range!.to : edge === 'to' ? props.range!.from : Math.min(downT, props.max)
  emit('update:range', { from: Math.min(a, t), to: Math.max(a, t) })
}

function onUp(e: PointerEvent) {
  if (!dragging.value) return
  dragging.value = false
  el.value!.releasePointerCapture(e.pointerId)
  if (!moved && !props.marking) emit('seek', Math.min(downT, props.max))
}

// Wheel zooms around the centre; a horizontal wheel or Shift scrubs.
function onWheel(e: WheelEvent) {
  e.preventDefault()
  if (e.shiftKey || Math.abs(e.deltaX) > Math.abs(e.deltaY)) {
    emit('seek', Math.min(props.max, props.center + ((e.deltaX || e.deltaY) / 600) * props.span))
  } else {
    emit('zoom', Math.min(30 * DAY, Math.max(10 * MIN, props.span * Math.exp(e.deltaY / 400))))
  }
}
</script>

<template>
  <div class="tl">
    <div class="names">
      <span v-for="t in tracks" :key="t.id" :class="{ hl: highlight === t.id }" @pointerenter="emit('hover', t.id)" @pointerleave="emit('hover', null)">{{ t.name }}</span>
    </div>
    <div class="main">
    <div
      ref="el" class="rows" :class="{ marking, dragging }"
      @pointerdown="onDown" @pointermove="onMove" @pointerup="onUp" @pointercancel="onUp" @wheel="onWheel"
    >
      <div
        v-for="t in tracks" :key="t.id" class="bar" :class="{ hl: highlight === t.id }"
        @pointerenter="emit('hover', t.id)" @pointerleave="emit('hover', null)"
      >
        <i v-for="(s, i) in visible(t)" :key="i" :class="s.kind" :style="{ left: s.left, width: s.width }" />
      </div>
      <span v-if="marking && range" class="mark" :style="{ left: pct(range.from) + '%', width: pct(range.to) - pct(range.from) + '%' }" />
      <span class="head" />
    </div>
    <div class="ticks tabular" aria-hidden="true"><span v-for="t in ticks" :key="t.left" :style="{ left: t.left }">{{ t.label }}</span></div>
    </div>
  </div>
</template>

<style scoped>
/* The names column on the left is mirrored by an empty column of the same width on the right,
   so the playhead in the middle of the tracks is also the middle of the screen. */
.tl { --side: clamp(72px, 13vw, 170px); display: grid; grid-template-columns: var(--side) minmax(0, 1fr) var(--side); column-gap: 14px; user-select: none; }
.names { display: flex; flex-direction: column; gap: 6px; padding: 5px 0; min-width: 0; }
.names span { height: 12px; line-height: 12px; font-size: 11px; color: var(--sec); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; transition: color 0.15s; }
.names span.hl { color: var(--text); }
.main { display: flex; flex-direction: column; gap: 6px; min-width: 0; overflow: hidden; }
.rows { position: relative; display: flex; flex-direction: column; gap: 6px; padding: 5px 0; cursor: grab; touch-action: none; }
.rows.dragging { cursor: grabbing; }
.rows.marking { cursor: col-resize; }
.bar { position: relative; height: 12px; border-radius: 4px; background: var(--track); overflow: hidden; transition: background 0.15s; }
.bar.hl { background: var(--track-hl); }
.bar i { position: absolute; top: 0; bottom: 0; }
.bar i.continuous { background: var(--rec); }
.bar i.event { background: var(--orange); }
.head { position: absolute; top: 0; bottom: 0; left: 50%; width: 2px; margin-left: -1px; border-radius: 1px; background: var(--text); pointer-events: none; }
.mark { position: absolute; top: 0; bottom: 0; min-width: 6px; box-sizing: border-box; border: 3px solid var(--yellow); border-radius: 7px; pointer-events: none; }
.ticks { position: relative; height: 14px; font-size: 11px; color: var(--sec); white-space: nowrap; }
.ticks span { position: absolute; top: 0; transform: translateX(-50%); }
</style>
