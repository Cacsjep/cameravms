<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import Icon from './Icon.vue'

// Play / pause with a speed ring around it, as in the user's acsui: drag along the ring (clockwise is
// faster, stops at 0.5x 1x 2x 4x 8x), click a point on it, or use the wheel over it; Up / Down or
// Left / Right change the speed while it has focus. The ring is thin and quiet at rest and grows on
// hover; the left half is reserved for reverse speeds. The speed shows above it while it is used.
const props = defineProps<{ playing: boolean; speed: number }>()
const emit = defineEmits<{ toggle: []; speed: [value: number] }>()

const SPEEDS = [0.5, 1, 2, 4, 8]
const SIZE = 64
const R = 27 // ring radius
const PLAY = 44 // play button
const C = SIZE / 2

// The stop shown: the parent's speed, or the one just picked until the parent has taken it (so quick
// wheel turns step on from the last pick, not from a value the parent has not updated yet).
const picked = ref<number | null>(null)
watch(() => props.speed, () => (picked.value = null))
const index = computed(() => {
  if (picked.value !== null) return picked.value
  let best = 1
  SPEEDS.forEach((s, i) => Math.abs(s - props.speed) < Math.abs(SPEEDS[best] - props.speed) && (best = i))
  return best
})
// Stop i sits at 30° + 30° i clockwise from 12 o'clock.
const angleOf = (i: number) => ((30 + 30 * i) * Math.PI) / 180
const point = (a: number, r = R) => [C + r * Math.sin(a), C - r * Math.cos(a)]
function arc(from: number, to: number, r = R) {
  const [x1, y1] = point(from, r)
  const [x2, y2] = point(to, r)
  const large = Math.abs(to - from) > Math.PI ? 1 : 0
  return `M ${x1} ${y1} A ${r} ${r} 0 ${large} ${to > from ? 1 : 0} ${x2} ${y2}`
}
const knob = computed(() => point(angleOf(index.value)))
const label = computed(() => `${SPEEDS[index.value]}×`)

const dragging = ref(false)
const lingering = ref(false)
let lingerTimer = 0
function set(i: number) {
  i = Math.max(0, Math.min(SPEEDS.length - 1, i))
  if (i === index.value) return
  picked.value = i
  emit('speed', SPEEDS[i])
  lingering.value = true
  clearTimeout(lingerTimer)
  lingerTimer = window.setTimeout(() => (lingering.value = false), 900)
}
onBeforeUnmount(() => clearTimeout(lingerTimer))

// The stop nearest to where the pointer is; the reverse half snaps to the slowest forward speed.
function pick(e: PointerEvent) {
  const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
  const a = Math.atan2(e.clientX - r.left - r.width / 2, -(e.clientY - r.top - r.height / 2))
  let best = 0
  SPEEDS.forEach((_, i) => Math.abs(angleOf(i) - a) < Math.abs(angleOf(best) - a) && (best = i))
  set(best)
}
function down(e: PointerEvent) {
  const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
  const d = Math.hypot(e.clientX - r.left - r.width / 2, e.clientY - r.top - r.height / 2)
  if (d <= PLAY / 2) return // the play button handles it
  dragging.value = true
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
  pick(e)
}
function move(e: PointerEvent) {
  if (dragging.value) pick(e)
}
function up() {
  if (!dragging.value) return
  dragging.value = false
  lingering.value = true
  clearTimeout(lingerTimer)
  lingerTimer = window.setTimeout(() => (lingering.value = false), 900)
}
function wheel(e: WheelEvent) {
  e.preventDefault()
  set(index.value + (e.deltaY < 0 ? 1 : e.deltaY > 0 ? -1 : 0))
}
function key(e: KeyboardEvent) {
  const d = e.key === 'ArrowUp' || e.key === 'ArrowRight' ? 1 : e.key === 'ArrowDown' || e.key === 'ArrowLeft' ? -1 : 0
  if (!d) return
  e.preventDefault()
  e.stopPropagation() // not the page's arrow keys (they change the page)
  set(index.value + d)
}
</script>

<template>
  <span
    class="dial" :class="{ active: dragging }" role="slider" aria-label="Playback speed" :aria-valuenow="SPEEDS[index]" aria-valuemin="0.5" aria-valuemax="8"
    :aria-valuetext="label" @pointerdown="down" @pointermove="move" @pointerup="up" @pointercancel="up" @wheel="wheel"
  >
    <svg class="ring" :viewBox="`0 0 ${SIZE} ${SIZE}`" shape-rendering="geometricPrecision" aria-hidden="true">
      <path class="reverse" :d="arc(-Math.PI, 0)" />
      <path class="track" :d="arc(0, Math.PI)" />
      <path class="speed" :d="arc(0, angleOf(index))" />
      <circle class="knob" :cx="knob[0]" :cy="knob[1]" r="4" />
    </svg>
    <button class="play" type="button" :aria-label="playing ? 'Pause' : 'Play'" :title="playing ? 'Pause' : 'Play'" @click="emit('toggle')" @keydown="key">
      <Icon :name="playing ? 'pause' : 'play'" />
    </button>
    <Transition name="chip"><span v-if="dragging || lingering" class="chip tabular">{{ label }}</span></Transition>
  </span>
</template>

<style scoped>
.dial { position: relative; display: inline-grid; place-items: center; width: 64px; height: 64px; flex: none; cursor: pointer; touch-action: none; }
/* "ring", not "svg": a scoped svg rule would also hit the play Icon's root svg (a child's root takes the parent's scope). */
.ring { position: absolute; inset: 0; width: 100%; height: 100%; overflow: visible; }
path { fill: none; stroke-linecap: round; transition: stroke-width 0.15s, stroke 0.15s, opacity 0.15s; }
.track { stroke: var(--sep); stroke-width: 2; }
.reverse { stroke: var(--sep); stroke-width: 2; opacity: 0.45; }
.speed { stroke: var(--accent); stroke-width: 2; opacity: 0.8; }
.knob { fill: var(--accent); stroke: var(--on-fill); stroke-width: 1.5; opacity: 0; transition: opacity 0.15s; }
.dial:hover .track, .dial.active .track, .dial:hover .speed, .dial.active .speed, .dial:hover .reverse, .dial.active .reverse { stroke-width: 3.5; }
.dial:hover .speed, .dial.active .speed { opacity: 1; }
.dial:hover .knob, .dial.active .knob { opacity: 1; }
.play {
  position: relative; display: grid; place-items: center; width: 44px; height: 44px; border-radius: 50%;
  background: var(--on-bg); color: var(--on-fg); transition: transform 0.12s;
}
.play:hover { background: color-mix(in srgb, var(--on-bg) 88%, var(--accent)); }
.play:active { transform: scale(0.95); }
.play:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
.chip {
  position: absolute; z-index: 5; bottom: calc(100% + 4px); left: 50%; transform: translateX(-50%); padding: 3px 8px; border-radius: 8px;
  background: var(--surface); color: var(--text); box-shadow: 0 0 0 1px var(--sep); font-size: 12px; font-weight: 600; white-space: nowrap; pointer-events: none;
}
.chip-enter-active, .chip-leave-active { transition: opacity 0.15s, transform 0.15s; }
.chip-enter-from, .chip-leave-to { opacity: 0; transform: translate(-50%, 4px) scale(0.92); }
</style>
