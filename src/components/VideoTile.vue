<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import type { PlayState } from '../player'
import type { Player, StreamStats } from '../video'
import { hueOf } from '../hue'
import Icon from './Icon.vue'

// One video pane. With real cameras it plays the stream it is given; with fake data it shows an
// animated stand-in so layout, states and timing can be judged.
const props = defineProps<{
  id: string
  name: string
  moving: boolean
  note?: string
  /** How the note is shown: with a spinner, with a warning icon, or as plain quiet text. */
  status?: 'loading' | 'warn'
  /** Keep the last picture, dimmed, behind the note (a stream that is reconnecting). */
  frozen?: boolean
  fit?: boolean
  portrait?: boolean
  /** Width / height of the picture; wins over `portrait`. */
  aspect?: number
  selected?: boolean
  highlighted?: boolean
  selectable?: boolean
  /** Real cameras: the pane keeps a video element even while it has nothing to play. */
  real?: boolean
  /**
   * Real video: where to connect and what to ask for. `offset` is the start inside a recording in
   * seconds (archive only); `paused` stops the stream but keeps the picture; `seq` changes on every seek,
   * so seeking to the same second still restarts.
   */
  stream?: { ws: string; rtsp: string; offset?: number; paused?: boolean; seq?: number; scale?: number }
  /**
   * Controls shown while the pointer is over the pane. `audio` is null when the camera has no sound;
   * `profiles` is null where no profile can be picked (archive plays what was recorded).
   */
  controls?: { audio: boolean | null; profiles: string[] | null; profile: string }
  /** Show resolution, frame rate, codec and bitrate over the picture. */
  diagnostics?: boolean
  /** The picture's time, for a snapshot's file name; now when not given. */
  at?: number
  /** Playback speed of a recording (1 = normal). */
  rate?: number
  /**
   * Live without a picked stream profile: the resolutions the camera offers ("1920x1080"), largest first.
   * The stream asks for the smallest one that still fills the pane, so small panes cost less.
   */
  sizes?: string[]
  /** Digital zoom with the wheel and panning by dragging (not on PTZ tiles: the camera zooms there). */
  zoomable?: boolean
}>()

const emit = defineEmits<{ pick: []; hover: [over: boolean]; state: [state: PlayState]; audio: [on: boolean]; profile: [name: string] }>()

// ---- Real player: connect, report state, and reconnect on its own with growing pauses ----
// Two video elements, stacked: the front one shows the picture. A live stream that changes (a resolution
// for a new pane size or zoom, a profile, sound) starts in the back one and is brought to the front only
// once it plays, so the picture never goes black in between.
const videoA = ref<HTMLVideoElement>()
const videoB = ref<HTMLVideoElement>()
const front = ref(0)
const video = computed(() => (front.value ? videoB.value : videoA.value))
const backVideo = () => (front.value ? videoA.value : videoB.value)
const waits = [1, 2, 5, 10, 30]
/** One started stream; `alive` turns false when it is replaced, so its late events are ignored. */
type Run = { alive: boolean; player?: Player; playing?: boolean }
let cur: Run | null = null // the stream in the front element
let next: Run | null = null // a live stream starting in the back element
let nextTimer = 0
let attempt = 0
let timer = 0
// The position last started; pausing at it keeps the picture, a seek while paused shows one new frame.
let shownAt = ''

// ---- Digital zoom: wheel over the pane zooms around the pointer, dragging pans, the badge resets ----
const MAX_ZOOM = 8
const zoom = ref(1)
const pan = ref({ x: 0, y: 0 }) // the picture's offset in pane pixels, always <= 0
// The stream asks for more pixels once the zoom has settled, not for every wheel step.
const zoomSettled = ref(1)
let zoomTimer = 0
watch(zoom, (z) => {
  clearTimeout(zoomTimer)
  zoomTimer = window.setTimeout(() => (zoomSettled.value = z), 700)
})
function clampPan(x: number, y: number, z: number) {
  const r = root.value?.getBoundingClientRect()
  if (!r) return { x: 0, y: 0 }
  return { x: Math.min(0, Math.max(r.width * (1 - z), x)), y: Math.min(0, Math.max(r.height * (1 - z), y)) }
}
function onWheel(e: WheelEvent) {
  if (!props.zoomable || !root.value) return
  e.preventDefault()
  const r = root.value.getBoundingClientRect()
  const px = e.clientX - r.left
  const py = e.clientY - r.top
  const z = zoom.value
  const next = Math.min(MAX_ZOOM, Math.max(1, z * Math.exp(-e.deltaY * 0.0015)))
  if (next === z) return
  // Keep the point under the pointer where it is.
  pan.value = next === 1 ? { x: 0, y: 0 } : clampPan(px - ((px - pan.value.x) * next) / z, py - ((py - pan.value.y) * next) / z, next)
  zoom.value = next < 1.02 ? 1 : next
}
let drag: { id: number; x: number; y: number; px: number; py: number; moved: boolean } | null = null
const dragging = ref(false)
function onDown(e: PointerEvent) {
  if (zoom.value === 1 || e.button !== 0 || (e.target as HTMLElement).closest('button, .ctl')) return
  drag = { id: e.pointerId, x: e.clientX, y: e.clientY, px: pan.value.x, py: pan.value.y, moved: false }
  root.value?.setPointerCapture(e.pointerId)
  dragging.value = true
}
function onMove(e: PointerEvent) {
  if (!drag || e.pointerId !== drag.id) return
  const dx = e.clientX - drag.x
  const dy = e.clientY - drag.y
  if (Math.abs(dx) + Math.abs(dy) > 3) drag.moved = true
  pan.value = clampPan(drag.px + dx, drag.py + dy, zoom.value)
}
let justPanned = false
function onUp(e: PointerEvent) {
  if (!drag || e.pointerId !== drag.id) return
  justPanned = drag.moved // the click that ends a drag does not pick the pane
  drag = null
  dragging.value = false
}
function onClick() {
  if (justPanned) return void (justPanned = false)
  if (props.selectable) emit('pick')
}
function resetZoom() {
  zoom.value = 1
  pan.value = { x: 0, y: 0 }
}
watch(() => props.zoomable, (on) => !on && resetZoom())
const boxStyle = computed(() => (zoom.value === 1 ? undefined : { transform: `translate(${pan.value.x}px, ${pan.value.y}px) scale(${zoom.value})` }))

// ---- Resolution that fits the pane ----
// The pane's size in device pixels, measured when it first plays and again (settled) when it is resized.
const root = ref<HTMLElement>()
const box = ref({ w: 0, h: 0 })
let resizeTimer = 0
const observer = new ResizeObserver(([e]) => {
  clearTimeout(resizeTimer)
  resizeTimer = window.setTimeout(() => {
    box.value = { w: e.contentRect.width, h: e.contentRect.height }
    pan.value = clampPan(pan.value.x, pan.value.y, zoom.value) // an enlarged or shrunk pane keeps the picture in view
  }, 300)
})
watch(root, (el, old) => {
  if (old) observer.unobserve(old)
  if (el) observer.observe(el)
})
/** The smallest offered resolution (same shape as the largest) with at least the pixels the pane shows. */
const fitSize = computed(() => {
  const list = (props.sizes ?? []).map((s) => s.split('x').map(Number)).filter(([w, h]) => w > 0 && h > 0)
  if (!list.length) return ''
  let { w, h } = box.value
  if ((!w || !h) && root.value) ({ width: w, height: h } = root.value.getBoundingClientRect())
  if (!w || !h) return ''
  const dpr = window.devicePixelRatio || 1
  const a = props.aspect || 16 / 9
  // The picture's width on screen: contained in the pane (fit) or covering it (fill).
  const picW = (props.fit ? Math.min(w, h * a) : Math.max(w, h * a)) * dpr * zoomSettled.value
  const need = picW * (picW / a) * 0.9 // a little smaller still looks sharp
  const shape = (s: number[]) => Math.max(s[0], s[1]) / Math.min(s[0], s[1])
  const same = list.filter((s) => Math.abs(shape(s) - shape(list[0])) < 0.03)
  const pick = [...same].reverse().find(([sw, sh]) => sw * sh >= need) ?? same[0]
  return pick.join('x')
})
/** The stream's RTSP address with the fitting resolution, unless a stream profile decides it. */
const rtsp = computed(() => (props.stream ? props.stream.rtsp + (fitSize.value ? `&resolution=${fitSize.value}` : '') : ''))

// What makes a stream start again. The offset is not in it: it follows the playhead, and a (re)start
// simply begins at the offset of that moment.
const position = computed(() => (props.stream ? [props.stream.ws, rtsp.value, props.stream.seq, props.stream.scale].join('|') : ''))

function end(r: Run | null) {
  if (!r) return
  r.alive = false
  r.player?.stop()
}

function close() {
  end(cur)
  cur = null
  clearTimeout(timer)
  cancelSwitch(false)
}

/** Drops a stream starting in the back element; `restart` starts the stream the usual way instead. */
function cancelSwitch(restart: boolean) {
  end(next)
  next = null
  clearTimeout(nextTimer)
  if (restart) start()
}

/** A live stream changed while the front one plays: start it behind and swap when it shows a picture. */
function switchTo(s: NonNullable<typeof props.stream>) {
  cancelSwitch(false)
  const el = backVideo()
  if (!el) return start()
  const r: Run = { alive: true }
  next = r
  shownAt = position.value
  nextTimer = window.setTimeout(() => r === next && cancelSwitch(true), 15000)
  import('../video')
    .then(({ play }) => {
      if (r.alive) r.player = play(el, s.ws, rtsp.value, undefined, events(r, s, false), 1)
    })
    .catch(() => r === next && cancelSwitch(true))
}

function takeOver(r: Run) {
  clearTimeout(nextTimer)
  next = null
  end(cur)
  cur = r
  r.playing = true
  front.value = front.value ? 0 : 1
  attempt = 0
  emit('state', 'playing')
}

function events(r: Run, s: NonNullable<typeof props.stream>, preview: boolean) {
  return (event: 'playing' | 'ended' | 'closed' | 'unsupported') => {
    if (!r.alive) return
    if (r === next) return event === 'playing' ? takeOver(r) : cancelSwitch(true)
    if (event === 'unsupported') {
      close() // no retry: the camera would send the same codec again
      emit('state', 'unsupported')
      return
    }
    if (event === 'closed') return again()
    if (event === 'ended') {
      // A recording played to its end: the playhead moves on to the next one. Live never ends.
      if (s.offset === undefined) again()
      return
    }
    attempt = 0
    r.playing = true
    emit('state', 'playing')
    if (preview) {
      video.value?.pause() // a seek while paused: show this one frame, then free the stream
      close()
    }
  }
}

/** The stream changed: live swaps seamlessly while a picture is showing; everything else starts anew. */
function restart() {
  const s = props.stream
  if (cur?.playing && s && !s.paused && s.offset === undefined && backVideo()) return switchTo(s)
  start()
}

function again() {
  close()
  emit('state', 'reconnecting')
  timer = window.setTimeout(() => start(true), waits[Math.min(attempt++, waits.length - 1)] * 1000)
}

function start(retry = false) {
  close()
  if (!retry) attempt = 0
  const s = props.stream
  if (!s || !video.value) return
  if (s.paused && shownAt === position.value) return // paused where it was playing: the picture stays
  const preview = !!s.paused
  shownAt = position.value
  emit('state', attempt ? 'reconnecting' : 'connecting')
  const r: Run = { alive: true }
  cur = r
  const el = video.value
  import('../video')
    .then(({ play }) => {
      if (r.alive) r.player = play(el, s.ws, rtsp.value, s.offset, events(r, s, preview), s.scale ?? 1)
    })
    .catch(() => r.alive && again())
}

// Playback speed. A new source resets playbackRate to the default, so both are set.
watch(
  [() => props.rate ?? 1, videoA, videoB],
  ([r, ...els]) => {
    for (const el of els) {
      if (!el) continue
      el.defaultPlaybackRate = r
      el.playbackRate = r
    }
  },
  { immediate: true, flush: 'post' },
)
// After render: the element must exist before a stream can start in it. A new element (first render)
// has no picture yet, so a paused stream shows one frame in it.
watch(videoA, () => (shownAt = ''))
watch([position, () => props.stream?.paused, videoA], () => restart(), { flush: 'post', immediate: true })
onBeforeUnmount(() => {
  close()
  observer.disconnect()
  clearTimeout(resizeTimer)
  clearTimeout(zoomTimer)
})

// ---- Diagnostics overlay ----
const stats = ref<StreamStats | null>(null)
let statsTimer = 0
watch(
  () => props.diagnostics && !!props.stream,
  (on) => {
    clearInterval(statsTimer)
    stats.value = null
    if (on) statsTimer = window.setInterval(() => (stats.value = cur?.player?.stats() ?? null), 1000)
  },
  { immediate: true },
)
onBeforeUnmount(() => clearInterval(statsTimer))
const diagLines = computed(() => {
  const st = stats.value
  if (!props.diagnostics || !props.stream) return []
  if (!st || !st.width) return ['Waiting for video…']
  const rate = st.kbps >= 1000 ? `${(st.kbps / 1000).toFixed(1)} Mbit/s` : `${Math.round(st.kbps)} kbit/s`
  const lines = [`${st.width}×${st.height}`, `${Math.round(st.fps)} fps`, st.codec || 'Codec unknown', rate]
  if (props.controls?.profiles) lines.push(props.controls.profile ? `Profile ${props.controls.profile}` : fitSize.value ? 'Sized for this pane' : 'Camera default stream')
  else if (props.stream.offset !== undefined) lines.push('Recording')
  if (props.controls?.audio !== null && props.controls) lines.push(props.controls.audio ? 'Sound on' : 'Sound off')
  return lines
})

// ---- Controls: snapshot, sound, stream profile ----
const menu = ref(false)
const p2 = (n: number) => String(n).padStart(2, '0')
function snapshot() {
  const el = video.value
  if (!el || !el.videoWidth) return
  const canvas = document.createElement('canvas')
  canvas.width = el.videoWidth
  canvas.height = el.videoHeight
  canvas.getContext('2d')!.drawImage(el, 0, 0)
  const d = new Date(props.at ?? Date.now())
  const stamp = `${d.getFullYear()}${p2(d.getMonth() + 1)}${p2(d.getDate())}_${p2(d.getHours())}${p2(d.getMinutes())}${p2(d.getSeconds())}`
  const file = `${props.name.replace(/[^\w.-]+/g, '_')}_${stamp}.jpg`
  canvas.toBlob(
    (blob) => {
      if (!blob) return
      const a = document.createElement('a')
      a.href = URL.createObjectURL(blob)
      a.download = file
      a.click()
      setTimeout(() => URL.revokeObjectURL(a.href), 2000)
    },
    'image/jpeg',
    0.92,
  )
}
function pickProfile(name: string) {
  menu.value = false
  emit('profile', name)
}
// The profile menu closes on a press outside it or Escape (not on leaving the pane: the browser reports
// a leave while the menu is being inserted, which closed it at once).
const moreEl = ref<HTMLElement>()
function outside(e: PointerEvent) {
  if (menu.value && moreEl.value && !moreEl.value.contains(e.target as Node)) menu.value = false
}
function escape(e: KeyboardEvent) {
  if (menu.value && e.key === 'Escape') {
    e.stopPropagation()
    menu.value = false
  }
}
watch(menu, (open) => {
  document.removeEventListener('pointerdown', outside, true)
  document.removeEventListener('keydown', escape, true)
  if (open) {
    document.addEventListener('pointerdown', outside, true)
    document.addEventListener('keydown', escape, true)
  }
})
onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', outside, true)
  document.removeEventListener('keydown', escape, true)
})
const showControls = computed(() => !!props.controls && !!props.stream && !props.selectable && (!props.note || props.frozen))

const seed = computed(() => hueOf(props.id))
</script>

<template>
  <div
    ref="root"
    class="tile"
    :role="selectable ? 'button' : undefined"
    :tabindex="selectable ? 0 : undefined"
    :class="{ selected, highlighted, empty: !!note && !frozen, frozen, 'menu-open': menu, zoomed: zoom > 1, panning: dragging }"
    :style="{ '--h': seed, '--dur': 14 + (seed % 9) + 's', '--ar': aspect || (portrait ? 9 / 16 : 16 / 9) }"
    :aria-pressed="selectable ? !!selected : undefined"
    @click="onClick"
    @wheel="onWheel"
    @pointerdown="onDown"
    @pointermove="onMove"
    @pointerup="onUp"
    @pointercancel="onUp"
    @touchstart.passive="(e: TouchEvent) => zoom > 1 && e.stopPropagation()"
    @keydown.enter.space.prevent="selectable && emit('pick')"
    @pointerenter="emit('hover', true)"
    @pointerleave="emit('hover', false)"
  >
    <span v-if="real" class="box" :class="{ hidden: !stream || (!!note && !frozen) }" :style="boxStyle" aria-hidden="true">
      <video ref="videoA" class="feed real" :class="{ fit, front: front === 0 }" :muted="!controls?.audio || front !== 0" playsinline />
      <video ref="videoB" class="feed real" :class="{ fit, front: front === 1 }" :muted="!controls?.audio || front !== 1" playsinline />
    </span>
    <span v-else-if="!note || frozen" class="box" :style="boxStyle" aria-hidden="true"><span class="feed" :class="{ paused: !moving || frozen, fit }"><i /><i /></span></span>
    <span class="name">{{ name }}</span>
    <span v-if="note" class="meta" :class="status" role="status">
      <Icon v-if="status === 'loading'" name="spinner" class="spin" /><Icon v-else-if="status === 'warn'" name="warn" />{{ note }}
    </span>
    <span v-if="diagLines.length && (!note || frozen)" class="diag tabular" aria-label="Stream details">
      <span v-for="l in diagLines" :key="l">{{ l }}</span>
    </span>
    <button v-if="zoom > 1" class="zbadge tabular" type="button" title="Back to the whole picture" aria-label="Reset zoom" @click.stop="resetZoom" @dblclick.stop @pointerdown.stop>
      {{ zoom.toFixed(1) }}×<Icon name="close" />
    </button>
    <slot />
    <span v-if="showControls" class="ctl" @click.stop @dblclick.stop @pointerdown.stop>
      <button class="cbtn" type="button" aria-label="Save a snapshot" title="Snapshot" @click="snapshot"><Icon name="snapshot" /></button>
      <button
        v-if="controls!.audio !== null" class="cbtn" :class="{ lit: controls!.audio }" type="button" :aria-pressed="!!controls!.audio"
        :aria-label="controls!.audio ? 'Turn sound off' : 'Turn sound on'" :title="controls!.audio ? 'Sound on' : 'Sound off'" @click="emit('audio', !controls!.audio)"
      >
        <Icon :name="controls!.audio ? 'sound' : 'mute'" />
      </button>
      <span v-if="controls!.profiles" ref="moreEl" class="more">
        <button class="cbtn" type="button" aria-label="Stream profile" title="Stream profile" aria-haspopup="menu" :aria-expanded="menu" @click="menu = !menu"><Icon name="more" /></button>
        <span v-if="menu" class="pmenu" role="menu" aria-label="Stream profile">
          <span class="phead">Stream profile</span>
          <button role="menuitemradio" :aria-checked="!controls!.profile" type="button" @click="pickProfile('')">
            <span>Camera default</span><Icon v-if="!controls!.profile" name="check" />
          </button>
          <button v-for="p in controls!.profiles" :key="p" role="menuitemradio" :aria-checked="controls!.profile === p" type="button" @click="pickProfile(p)">
            <span>{{ p }}</span><Icon v-if="controls!.profile === p" name="check" />
          </button>
        </span>
      </span>
    </span>
  </div>
</template>

<style scoped>
.tile {
  user-select: none; -webkit-user-select: none;
  position: relative; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 2px;
  min-width: 0; min-height: 0; padding: 12px 14px; border-radius: var(--r); background: var(--panel); overflow: hidden; text-align: center;
  font-size: 13px; transition: box-shadow 0.15s;
}
/* Rings are drawn above the picture. */
.tile::after { content: ''; position: absolute; inset: 0; border-radius: inherit; pointer-events: none; transition: box-shadow 0.15s; }
.tile.highlighted::after { box-shadow: inset 0 0 0 2px rgba(255, 255, 255, 0.55); }
.tile.selected::after { box-shadow: inset 0 0 0 3px var(--yellow); }
/* The name shows only while the pointer is over the tile (or its timeline track). */
.name { position: absolute; top: 12px; left: 14px; right: 14px; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; opacity: 0; text-shadow: 0 1px 6px rgba(0, 0, 0, 0.6); transition: opacity 0.15s; }
.tile:hover .name, .tile.highlighted .name, .tile:focus-visible .name { opacity: 1; }
.tile.empty .name { text-shadow: none; }
.meta { position: relative; display: flex; flex-direction: column; align-items: center; gap: 6px; color: var(--sec); }
.meta.warn svg { color: var(--orange); }
.spin { animation: spin 0.9s linear infinite; }
@keyframes spin { to { transform: rotate(360deg); } }
.tile.frozen .box { opacity: 0.35; }
.box.hidden { visibility: hidden; }
/* Real video: the browser scales the picture; "fit" shows all of it, otherwise it fills the pane. */
.feed.real { width: 100%; height: 100%; background: #000; object-fit: cover; }
.feed.real.fit { width: 100%; height: 100%; object-fit: contain; }
/* Both elements share the box; the front one covers the other (its black background included). */
.box > .feed.real { grid-area: 1 / 1; }
.box > .feed.real.front { z-index: 1; }
/* Text sits on the picture, so it stays light in both themes. */
.tile:not(.empty) { color: #fff; }
.tile:not(.empty) .meta { color: rgba(255, 255, 255, 0.72); }
.box { position: absolute; inset: 0; display: grid; place-items: center; container-type: size; background: #1c1c1e; }
.feed {
  position: relative; width: 100%; height: 100%; overflow: hidden;
  background: linear-gradient(160deg, hsl(var(--h) 22% 17%), hsl(calc(var(--h) + 40) 26% 8%));
}
/* Keep the picture's own shape (16:9, or 9:16 for rotated cameras) inside the pane instead of filling it. */
.feed.fit { width: min(100cqw, calc(100cqh * var(--ar))); height: min(100cqh, calc(100cqw / var(--ar))); }
.feed i {
  position: absolute; width: 38%; aspect-ratio: 1; border-radius: 50%; filter: blur(40px);
  background: hsl(calc(var(--h) + 20) 45% 40% / 0.5); animation: drift var(--dur) ease-in-out infinite alternate;
}
.feed i + i { width: 24%; background: hsl(calc(var(--h) - 30) 40% 55% / 0.35); animation-duration: calc(var(--dur) * 0.6); animation-direction: alternate-reverse; }
.feed.paused i { animation-play-state: paused; }
@keyframes drift {
  from { transform: translate(-20%, 120%); }
  to { transform: translate(230%, 10%); }
}
@media (prefers-reduced-motion: reduce) { .feed i { animation: none; } }
/* Stream details: small light text on a dark plate, bottom right just above the controls. */
.diag {
  position: absolute; right: 10px; bottom: 50px; z-index: 2; display: flex; flex-direction: column; align-items: flex-start; gap: 1px;
  padding: 6px 9px; border-radius: 8px; background: rgba(0, 0, 0, 0.6); color: #fff; font-size: 11px; line-height: 1.35; text-align: left; pointer-events: none;
}
/* Digital zoom: the picture is scaled inside the pane; the badge top right resets it. */
.box { transform-origin: 0 0; }
.tile.zoomed { cursor: grab; }
.tile.zoomed.panning { cursor: grabbing; }
.tile.zoomed .name { right: 86px; }
.zbadge {
  position: absolute; top: 9px; right: 10px; z-index: 3; display: flex; align-items: center; gap: 3px; height: 26px; padding: 0 6px 0 9px;
  border-radius: 9px; background: rgba(0, 0, 0, 0.6); color: #fff; font-size: 12px; font-weight: 600; cursor: pointer;
}
.zbadge:hover { background: rgba(0, 0, 0, 0.8); }
.zbadge :deep(svg) { width: 14px; height: 14px; }
/* Snapshot, sound and stream profile: a small dark bar, bottom right, while the pointer is over the pane. */
.ctl {
  position: absolute; right: 10px; bottom: 10px; z-index: 3; display: flex; gap: 2px; padding: 3px; border-radius: 12px;
  background: rgba(0, 0, 0, 0.6); color: #fff; opacity: 0; transition: opacity 0.15s;
}
.tile:hover .ctl, .tile:focus-within .ctl, .tile.menu-open .ctl { opacity: 1; }
.cbtn { display: grid; place-items: center; width: 30px; height: 30px; border-radius: 9px; color: inherit; transition: background 0.12s, color 0.12s; }
.cbtn:hover { background: rgba(255, 255, 255, 0.14); }
.cbtn:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
.cbtn.lit { color: var(--yellow); }
.cbtn :deep(svg) { width: 18px; height: 18px; }
.more { position: relative; }
.pmenu {
  position: absolute; right: 0; bottom: calc(100% + 8px); min-width: 190px; max-height: 240px; overflow-y: auto; padding: 5px; border-radius: 14px;
  display: flex; flex-direction: column; background: var(--surface); color: var(--text); box-shadow: 0 12px 36px rgba(0, 0, 0, 0.5), 0 0 0 1px var(--sep);
  font-size: 13px; text-align: left;
}
.phead { padding: 6px 10px 4px; color: var(--sec); font-size: 11px; }
.pmenu button { display: flex; align-items: center; justify-content: space-between; gap: 10px; min-height: 34px; padding: 0 10px; border-radius: 9px; }
.pmenu button:hover { background: var(--surface-hover); }
.pmenu button span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
</style>
