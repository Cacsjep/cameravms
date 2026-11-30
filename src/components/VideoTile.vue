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
}>()

const emit = defineEmits<{ pick: []; hover: [over: boolean]; state: [state: PlayState]; audio: [on: boolean]; profile: [name: string] }>()

// ---- Real player: connect, report state, and reconnect on its own with growing pauses ----
const video = ref<HTMLVideoElement>()
const waits = [1, 2, 5, 10, 30]
let player: Player | undefined
let run = 0
let attempt = 0
let timer = 0
// The position last started; pausing at it keeps the picture, a seek while paused shows one new frame.
let shownAt = ''

// What makes a stream start again. The offset is not in it: it follows the playhead, and a (re)start
// simply begins at the offset of that moment.
const position = computed(() => (props.stream ? [props.stream.ws, props.stream.rtsp, props.stream.seq, props.stream.scale].join('|') : ''))

function close() {
  run++
  clearTimeout(timer)
  player?.stop()
  player = undefined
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
  const mine = run
  import('../video')
    .then(({ play }) => {
      if (mine !== run || !video.value) return
      player = play(video.value, s.ws, s.rtsp, s.offset, (event) => {
        if (mine !== run) return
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
        emit('state', 'playing')
        if (preview) {
          video.value?.pause() // a seek while paused: show this one frame, then free the stream
          close()
        }
      }, s.scale ?? 1)
    })
    .catch(() => mine === run && again())
}

// Playback speed. A new source resets playbackRate to the default, so both are set.
watch(
  [() => props.rate ?? 1, video],
  ([r, el]) => {
    if (!el) return
    el.defaultPlaybackRate = r
    el.playbackRate = r
  },
  { immediate: true, flush: 'post' },
)
// After render: the element must exist before a stream can start in it. A new element (first render)
// has no picture yet, so a paused stream shows one frame in it.
watch(video, () => (shownAt = ''))
watch([position, () => props.stream?.paused, video], () => start(), { flush: 'post', immediate: true })
onBeforeUnmount(close)

// ---- Diagnostics overlay ----
const stats = ref<StreamStats | null>(null)
let statsTimer = 0
watch(
  () => props.diagnostics && !!props.stream,
  (on) => {
    clearInterval(statsTimer)
    stats.value = null
    if (on) statsTimer = window.setInterval(() => (stats.value = player?.stats() ?? null), 1000)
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
  if (props.controls?.profiles) lines.push(props.controls.profile ? `Profile ${props.controls.profile}` : 'Camera default stream')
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
    class="tile"
    :role="selectable ? 'button' : undefined"
    :tabindex="selectable ? 0 : undefined"
    :class="{ selected, highlighted, empty: !!note && !frozen, frozen, 'menu-open': menu }"
    :style="{ '--h': seed, '--dur': 14 + (seed % 9) + 's', '--ar': aspect || (portrait ? 9 / 16 : 16 / 9) }"
    :aria-pressed="selectable ? !!selected : undefined"
    @click="selectable && emit('pick')"
    @keydown.enter.space.prevent="selectable && emit('pick')"
    @pointerenter="emit('hover', true)"
    @pointerleave="emit('hover', false)"
  >
    <span v-if="real" class="box" :class="{ hidden: !stream || (!!note && !frozen) }" aria-hidden="true">
      <video ref="video" class="feed real" :class="{ fit }" :muted="!controls?.audio" playsinline />
    </span>
    <span v-else-if="!note || frozen" class="box" aria-hidden="true"><span class="feed" :class="{ paused: !moving || frozen, fit }"><i /><i /></span></span>
    <span class="name">{{ name }}</span>
    <span v-if="note" class="meta" :class="status" role="status">
      <Icon v-if="status === 'loading'" name="spinner" class="spin" /><Icon v-else-if="status === 'warn'" name="warn" />{{ note }}
    </span>
    <span v-if="diagLines.length && (!note || frozen)" class="diag tabular" aria-label="Stream details">
      <span v-for="l in diagLines" :key="l">{{ l }}</span>
    </span>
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
