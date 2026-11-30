<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { api, type Placed } from '../api'
import { go } from '../router'
import { allTiles, isPortrait, refresh, store, fail } from '../store'
import { hueOf } from '../hue'
import Field from '../components/Field.vue'
import Icon from '../components/Icon.vue'

// View builder: cameras are dragged onto a 20 x 20 grid, then moved and resized there.
const props = defineProps<{ id: string }>()

const N = 20
const MIN = 2
const MAX_TILES = 6

interface Rect { x: number; y: number; w: number; h: number }

// An id the backend does not know is a new view: it is created by the first Save, not before.
const found = store.views.find((v) => v.id === props.id)
const name = ref(found?.name ?? 'New view')
const tiles = reactive<Placed[]>(found ? found.tiles.map((t) => ({ ...t })) : [])
const sel = ref<string | null>(null)
const canvas = ref<HTMLElement>()
const ghost = ref<Rect | null>(null)
const armed = ref(false)
const nameError = computed(() => (!name.value.trim() ? 'Name is required' : name.value.trim().length > 40 ? 'Name can be at most 40 characters' : ''))
const tilesError = computed(() => (tiles.length ? '' : 'Add at least one camera to the view'))

const isPlaced = (id: string) => tiles.some((t) => t.channel === id)
const full = computed(() => tiles.length >= MAX_TILES)
const info = (id: string) => allTiles.value.find((t) => t.channel.id === id)?.channel

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v))

function hits(r: Rect, except?: string) {
  return tiles.some((t) => t.channel !== except && r.x < t.x + t.w && t.x < r.x + r.w && r.y < t.y + t.h && t.y < r.y + r.h)
}

function cell(e: PointerEvent) {
  const b = canvas.value!.getBoundingClientRect()
  return {
    x: ((e.clientX - b.left) / b.width) * N,
    y: ((e.clientY - b.top) / b.height) * N,
    inside: e.clientX >= b.left && e.clientX <= b.right && e.clientY >= b.top && e.clientY <= b.bottom,
  }
}

function track(move: (e: PointerEvent) => void, done: () => void = () => {}) {
  const up = () => {
    window.removeEventListener('pointermove', move)
    window.removeEventListener('pointerup', up)
    window.removeEventListener('pointercancel', up)
    done()
  }
  window.addEventListener('pointermove', move)
  window.addEventListener('pointerup', up)
  window.addEventListener('pointercancel', up)
}

// A change is applied only where it does not overlap another tile, so tiles never stack.
function startMove(e: PointerEvent, t: Placed) {
  if (e.button !== 0) return
  sel.value = t.channel
  const c = cell(e)
  const ox = c.x - t.x
  const oy = c.y - t.y
  track((ev) => {
    const p = cell(ev)
    const r = { x: clamp(Math.round(p.x - ox), 0, N - t.w), y: clamp(Math.round(p.y - oy), 0, N - t.h), w: t.w, h: t.h }
    if (!hits(r, t.channel)) Object.assign(t, r)
  })
}

function startResize(e: PointerEvent, t: Placed) {
  if (e.button !== 0) return
  sel.value = t.channel
  track((ev) => {
    const p = cell(ev)
    const r = { x: t.x, y: t.y, w: clamp(Math.round(p.x) - t.x, MIN, N - t.x), h: clamp(Math.round(p.y) - t.y, MIN, N - t.y) }
    if (!hits(r, t.channel)) Object.assign(t, r)
  })
}

/** Largest square around a cell that fits without overlap. */
function fitAt(cx: number, cy: number): Rect | null {
  for (const s of [8, 6, 5, 4, 3, 2]) {
    const r = { x: clamp(Math.round(cx - s / 2), 0, N - s), y: clamp(Math.round(cy - s / 2), 0, N - s), w: s, h: s }
    if (!hits(r)) return r
  }
  return null
}

function firstFree(): Rect | null {
  for (const s of [10, 8, 6, 5, 4, 3, 2]) {
    for (let y = 0; y <= N - s; y++) {
      for (let x = 0; x <= N - s; x++) {
        const r = { x, y, w: s, h: s }
        if (!hits(r)) return r
      }
    }
  }
  return null
}

function add(id: string, r: Rect) {
  tiles.push({ channel: id, x: r.x, y: r.y, w: r.w, h: r.h })
  sel.value = id
}

// Drag a camera from the list onto the grid; a plain click places it in the first free spot.
function startNew(e: PointerEvent, id: string) {
  if (e.button !== 0 || isPlaced(id) || full.value) return
  const sx = e.clientX
  const sy = e.clientY
  let moved = false
  track(
    (ev) => {
      if (!moved && Math.hypot(ev.clientX - sx, ev.clientY - sy) < 6) return
      moved = true
      const p = cell(ev)
      ghost.value = p.inside ? fitAt(p.x, p.y) : null
    },
    () => {
      const r = moved ? ghost.value : firstFree()
      if (r) add(id, r)
      ghost.value = null
    },
  )
}

function remove(id: string) {
  const i = tiles.findIndex((t) => t.channel === id)
  if (i >= 0) tiles.splice(i, 1)
  if (sel.value === id) sel.value = null
}

// Keyboard: arrows move the selected tile, Shift+arrows resize it, Delete removes it.
function onKey(e: KeyboardEvent) {
  if ((e.target as HTMLElement).closest('input')) return
  const t = tiles.find((x) => x.channel === sel.value)
  if (!t) return
  if (e.key === 'Delete' || e.key === 'Backspace') {
    e.preventDefault()
    return remove(t.channel)
  }
  const steps: Record<string, [number, number]> = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }
  const d = steps[e.key]
  if (!d) return
  e.preventDefault()
  const r = e.shiftKey
    ? { x: t.x, y: t.y, w: clamp(t.w + d[0], MIN, N - t.x), h: clamp(t.h + d[1], MIN, N - t.y) }
    : { x: clamp(t.x + d[0], 0, N - t.w), y: clamp(t.y + d[1], 0, N - t.h), w: t.w, h: t.h }
  if (!hits(r, t.channel)) Object.assign(t, r)
}
onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))

const box = (r: Rect) => ({ left: r.x * 5 + '%', top: r.y * 5 + '%', width: r.w * 5 + '%', height: r.h * 5 + '%' })

async function save() {
  if (nameError.value || tilesError.value) return
  try {
    await api.saveView({ id: props.id, name: name.value.trim() || 'View', tiles: tiles.map((t) => ({ ...t })) })
    await refresh()
    go('config', 'views')
  } catch (e) {
    fail(e)
  }
}

async function removeView() {
  if (!found) return go('config', 'views') // never saved: nothing to delete
  if (!armed.value) {
    armed.value = true
    setTimeout(() => (armed.value = false), 3000)
    return
  }
  try {
    await api.deleteView(props.id)
    await refresh()
    go('config', 'views')
  } catch (e) {
    fail(e)
  }
}
</script>

<template>
  <div class="screen">
    <div class="panel builder">
      <aside>
        <Field v-model="name" label="Name" icon="name" :error="nameError" />
        <p v-if="!nameError && tilesError" class="err" role="alert">{{ tilesError }}</p>
        <h2 class="cap">Cameras</h2>
        <button
          v-for="t in allTiles" :key="t.channel.id" class="cam"
          :class="{ used: isPlaced(t.channel.id) || full }"
          :disabled="isPlaced(t.channel.id) || full"
          @pointerdown="startNew($event, t.channel.id)"
        >
          <span class="label" data-cut>{{ t.channel.name }}</span>
          <span class="cut end"><span class="go"><Icon :name="isPlaced(t.channel.id) ? 'check' : 'plus'" /></span></span>
        </button>
      </aside>
      <div class="stage">
        <div ref="canvas" class="canvas" @pointerdown.self="sel = null">
          <div
            v-for="t in tiles" :key="t.channel" class="t" :class="{ sel: sel === t.channel }"
            :style="box(t)" tabindex="0"
            @pointerdown="startMove($event, t)" @focus="sel = t.channel"
          >
            <div class="in" :class="{ portrait: info(t.channel) && isPortrait(info(t.channel)!) }" :style="{ '--h': hueOf(t.channel) }">
              <span>{{ info(t.channel)?.name ?? t.channel }}</span>
              <button class="x" aria-label="Remove from view" @pointerdown.stop @click="remove(t.channel)"><Icon name="close" /></button>
              <span class="grip" aria-hidden="true" @pointerdown.stop="startResize($event, t)" />
            </div>
          </div>
          <div v-if="ghost" class="ghost" :style="box(ghost)"><div /></div>
        </div>
      </div>
    </div>
    <div class="notch tl"><button class="pill" @click="go('config', 'views')"><Icon name="back" />Views</button></div>
    <div class="notch tr"><button class="pill icon danger" :class="{ armed }" :aria-label="!found ? 'Discard view' : armed ? 'Press again to delete the view' : 'Delete view'" @click="removeView"><Icon :name="armed ? 'check' : 'trash'" /></button></div>
    <div class="notch bc"><button class="pill primary" :disabled="!!nameError || !!tilesError" @click="save">Save</button></div>
  </div>
</template>

<style scoped>
.builder { display: flex; flex-wrap: wrap; gap: 16px 20px; box-sizing: border-box; padding: 72px 16px 80px; }
aside { flex: 0 0 280px; display: flex; flex-direction: column; gap: 4px; min-width: 0; }
aside .cap { margin: 10px 0 2px; }
.cam {
  position: relative; display: flex; align-items: center; height: 40px; overflow: hidden;
  padding: 0 50px 0 14px; border-radius: 12px; font-size: 14px;
  background: var(--strip); text-align: left; cursor: grab; touch-action: none; user-select: none;
  transition: background 0.15s, opacity 0.15s;
}
.cam:hover:not(:disabled) { background: var(--strip-hover); }
.cam.used { opacity: 0.35; cursor: default; }
.cam .label { min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.cam .cut.end { padding: 0 4px; border-radius: 20px 0 0 20px; }
.cam .cut.end > .go { width: 32px; height: 32px; border-radius: 16px; }
.cam:hover:not(:disabled) .go { background: var(--group-hover); }

.stage { flex: 1 1 420px; min-width: 0; min-height: 260px; display: grid; place-items: center; container-type: size; }
.canvas {
  position: relative; width: min(100cqw, calc(100cqh * 16 / 9)); height: min(100cqh, calc(100cqw * 9 / 16));
  border-radius: 12px; overflow: hidden; background-color: var(--bg); touch-action: none; user-select: none;
  background-image:
    linear-gradient(to right, color-mix(in srgb, var(--sep) 55%, transparent) 1px, transparent 1px),
    linear-gradient(to bottom, color-mix(in srgb, var(--sep) 55%, transparent) 1px, transparent 1px);
  background-size: 5% 5%;
}
.t { position: absolute; box-sizing: border-box; padding: 2px; cursor: grab; touch-action: none; outline: none; transition: left 0.08s, top 0.08s, width 0.08s, height 0.08s; }
.t:active { cursor: grabbing; }
.in {
  position: relative; width: 100%; height: 100%; box-sizing: border-box; padding: 8px 10px; border-radius: 9px; overflow: hidden;
  color: #fff; font-size: 12px; font-weight: 500;
  background:
    radial-gradient(circle at 30% 75%, hsl(calc(var(--h) + 20) 45% 40% / 0.55), transparent 55%),
    radial-gradient(circle at 78% 30%, hsl(calc(var(--h) - 30) 40% 55% / 0.35), transparent 45%),
    linear-gradient(160deg, hsl(var(--h) 22% 19%), hsl(calc(var(--h) + 40) 26% 9%));
}
.t.sel .in { outline: 2px solid #fff; outline-offset: -2px; }
.x {
  position: absolute; top: 5px; right: 5px; width: 28px; height: 28px; border-radius: 14px; display: none;
  align-items: center; justify-content: center; background: rgba(0, 0, 0, 0.55); color: #fff;
}
.t:hover .x, .t.sel .x { display: flex; }
.grip { position: absolute; right: 0; bottom: 0; width: 26px; height: 26px; cursor: nwse-resize; }
.grip::after {
  content: ''; position: absolute; right: 6px; bottom: 6px; width: 10px; height: 10px;
  border-right: 3px solid rgba(255, 255, 255, 0.85); border-bottom: 3px solid rgba(255, 255, 255, 0.85); border-bottom-right-radius: 6px;
}
.ghost { position: absolute; box-sizing: border-box; padding: 2px; pointer-events: none; }
.ghost div { width: 100%; height: 100%; box-sizing: border-box; border: 2px dashed var(--accent); border-radius: 9px; }
</style>
