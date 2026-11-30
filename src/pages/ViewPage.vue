<script lang="ts">
// Kept while the app runs, so coming back from Configuration finds the same mode, page, time and speed.
const kept = { mode: 'live' as 'live' | 'archive', playhead: 0, playing: true, speed: 1, span: 0, screenIndex: 0 }
</script>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { api, fake, streamUrl, type Placed } from '../api'
import { go } from '../router'
import { allTiles, deviceProblem, fail, pollDevices, isPortrait, loadRecordings, segEnd, store, usable, type Tile } from '../store'
import { connect, drop, playState, setState } from '../player'
import { settings } from '../settings'
import Icon from '../components/Icon.vue'
import Timeline from '../components/Timeline.vue'
import DateTimePicker from '../components/DateTimePicker.vue'
import VideoTile from '../components/VideoTile.vue'
import PtzControls from '../components/PtzControls.vue'
import SpeedDial from '../components/SpeedDial.vue'

const HOUR = 3_600_000

const mode = ref(kept.mode)
const now = ref(Date.now())
const playhead = ref(kept.playhead || Date.now() - 2 * HOUR)
const playing = ref(kept.playing)
/** Archive playback speed, set on the ring around the play button. */
const speed = ref(kept.speed)
const range = ref<{ from: number; to: number } | null>(null)
const span = ref(kept.span || 24 * HOUR)
// Export is a mode: press Export, mark the range, press Export again.
const marking = ref(false)
const selected = ref<string[]>([])
const hover = ref<string | null>(null)
const screenIndex = ref(kept.screenIndex)
watch([mode, playhead, playing, speed, span, screenIndex], () => {
  Object.assign(kept, { mode: mode.value, playhead: playhead.value, playing: playing.value, speed: speed.value, span: span.value, screenIndex: screenIndex.value })
})
const toast = ref('')
const menu = ref(false)
const picking = ref(false)
const timeBtn = ref<HTMLElement>()

// Screens: automatic pages over all cameras, then each saved view.
const screens = computed(() => {
  const all = allTiles.value
  const size = all.length <= 4 ? Math.max(1, all.length) : 6
  const out: { label: string; tiles: Tile[]; layout?: Record<string, Placed> }[] = []
  const pages = Math.max(1, Math.ceil(all.length / size))
  for (let i = 0; i < pages; i++) {
    out.push({ label: pages > 1 ? `All cameras ${i + 1}/${pages}` : 'All cameras', tiles: all.slice(i * size, (i + 1) * size) })
  }
  for (const v of store.views) {
    const placed = v.tiles.filter((p) => all.some((t) => t.channel.id === p.channel))
    if (!placed.length) continue
    out.push({
      label: v.name,
      tiles: placed.map((p) => all.find((t) => t.channel.id === p.channel)!),
      layout: Object.fromEntries(placed.map((p) => [p.channel, p])),
    })
  }
  return out
})
const screen = computed(() => screens.value[Math.min(screenIndex.value, screens.value.length - 1)])
const screenTiles = computed(() => screen.value?.tiles ?? [])
// Double-click a tile to see it alone; double-click again to go back. In Archive the timeline then shows only that camera.
const solo = ref<string | null>(null)
const soloTile = computed(() => screenTiles.value.find((t) => t.channel.id === solo.value))
const tiles = computed(() => (soloTile.value ? [soloTile.value] : screenTiles.value))
function enlarge(id: string) {
  if (screenTiles.value.length < 2) return
  solo.value = solo.value === id ? null : id
  selected.value = []
  hover.value = null
}
const cols = computed(() => (tiles.value.length <= 1 ? 1 : tiles.value.length <= 4 ? 2 : 3))
const rows = computed(() => Math.ceil(tiles.value.length / cols.value))

// A saved view places its tiles on a 20 x 20 grid; automatic pages use an even grid.
const gridStyle = computed(() => {
  const n = (count: number) => `repeat(${count}, minmax(0, 1fr))`
  return screen.value?.layout && !soloTile.value
    ? { gridTemplateColumns: n(20), gridTemplateRows: n(20) }
    : { gridTemplateColumns: n(cols.value), gridTemplateRows: n(rows.value) }
})
function placeStyle(id: string) {
  const p = soloTile.value ? undefined : screen.value?.layout?.[id]
  return p ? { gridColumn: `${p.x + 1} / span ${p.w}`, gridRow: `${p.y + 1} / span ${p.h}` } : undefined
}

let toastTimer = 0
function say(text: string, ms = 1400) {
  toast.value = text
  clearTimeout(toastTimer)
  toastTimer = window.setTimeout(() => (toast.value = ''), ms)
}

function step(d: number) {
  const n = screens.value.length
  if (n < 2) return
  pick((screenIndex.value + d + n) % n)
}

function pick(i: number) {
  screenIndex.value = i
  solo.value = null
  selected.value = []
  menu.value = false
}

watch(tiles, (list) => list.forEach((t) => loadRecordings(t.channel.id)), { immediate: true })
// Recordings change while one watches: a clip being written grows, new clips appear. Archive reads them
// again on entering and every 30 seconds.
function reloadRecordings() {
  tiles.value.forEach((t) => loadRecordings(t.channel.id, true))
}

const tracks = computed(() => tiles.value.map((t) => ({ id: t.channel.id, name: t.channel.name, segments: store.recordings[t.channel.id] ?? [] })))

function hasFootage(id: string, t: number) {
  return (store.recordings[id] ?? []).some((s) => s.start <= t && segEnd(s) >= t)
}
function segmentAt(id: string, t: number) {
  const list = (store.recordings[id] ?? []).filter((s) => s.recordingId)
  return list.find((s) => s.start <= t && t < segEnd(s)) ?? list.find((s) => s.start <= t && segEnd(s) >= t)
}

// What a pane shows instead of (or over) its picture. Order matters: a camera problem hides everything else.
interface Note { text: string; status?: 'loading' | 'warn'; frozen?: boolean }
function note(t: Tile): Note | undefined {
  if (!t.device.reachable) return { text: deviceProblem(t.device), status: 'warn' }
  const state = playState(t.channel.id)
  if (mode.value === 'archive') {
    if (!t.device.disks.some(usable)) return { text: 'No storage', status: 'warn' }
    if (!hasFootage(t.channel.id, playhead.value)) return { text: 'No recording' }
    if (state === 'unsupported') return { text: 'Codec not supported', status: 'warn' }
    if (state === 'reconnecting') return { text: 'Reconnecting…', status: 'loading', frozen: true }
    return state === 'playing' ? undefined : { text: 'Loading…', status: 'loading' }
  }
  if (state === 'unsupported') return { text: 'Codec not supported', status: 'warn' }
  if (state === 'connecting') return { text: 'Connecting…', status: 'loading' }
  if (state === 'reconnecting') return { text: 'Reconnecting…', status: 'loading', frozen: true }
  return undefined
}

// Every pane that comes into view starts its stream; a seek or a mode change restarts all of them.
watch([tiles, mode], () => tiles.value.forEach((t) => connect(t.channel.id)), { immediate: true })
// Real video. Live asks the camera for H.264, with the stream profile and sound picked on the tile.
// Archive plays the recording at `streamAt`: the playhead while it runs, the settled position after a
// seek. `offset` always says where that is inside the recording, but a tile only (re)starts for a new
// recording, a seek or resume (`seq`), a speed change, sound, or the tab coming back, and then starts
// right there; it never restarts while the playhead simply runs on, nor for every step of a drag.
const streamAt = ref(playhead.value)
const seq = ref(0)
const hidden = ref(document.hidden)
function prefs(t: Tile) {
  return settings.tiles[t.channel.id] ?? {}
}
function stream(t: Tile) {
  if (fake || !t.device.reachable || hidden.value) return undefined
  const [deviceId, source = '1'] = t.channel.id.split('/')
  const ws = streamUrl(deviceId)
  const media = 'rtsp://localhost/axis-media/media.amp'
  const p = prefs(t)
  const audio = t.device.audio && p.audio ? 1 : 0
  if (mode.value === 'live') {
    const profile = p.profile && t.device.streamProfiles.some((x) => x.name === p.profile) ? `&streamprofile=${encodeURIComponent(p.profile)}` : ''
    return { ws, rtsp: `${media}?camera=${source}${profile}&videocodec=h264&audio=${audio}` }
  }
  const seg = segmentAt(t.channel.id, streamAt.value)
  if (!seg) return undefined
  return {
    ws,
    rtsp: `${media}?recordingid=${encodeURIComponent(seg.recordingId!)}&audio=${audio}`,
    offset: Math.max(0, Math.floor((streamAt.value - seg.start) / 1000)),
    paused: !playing.value,
    seq: seq.value,
    scale: speed.value,
  }
}
// What the tile's controls show and change. Kept per browser and camera channel.
function controlsFor(t: Tile) {
  const p = prefs(t)
  return {
    audio: t.device.audio ? !!p.audio : null,
    profiles: mode.value === 'live' ? t.device.streamProfiles.map((x) => x.name) : null,
    profile: p.profile && t.device.streamProfiles.some((x) => x.name === p.profile) ? p.profile : '',
  }
}
// PTZ in live view, on channels the camera can pan, tilt or zoom.
function ptzSource(t: Tile): string | undefined {
  if (mode.value !== 'live' || !t.device.reachable) return undefined
  const source = t.channel.id.split('/')[1] ?? '1'
  return t.device.ptz?.includes(Number(source)) ? source : undefined
}
function setPref(t: Tile, patch: { audio?: boolean; profile?: string }) {
  settings.tiles = { ...settings.tiles, [t.channel.id]: { ...prefs(t), ...patch } }
}

// While playing, time where no tile has footage is skipped: event recordings are often a few seconds
// long with long gaps, and playing through the gaps would mostly show "No recording".
function skipGap() {
  if (tracks.value.some((t) => hasFootage(t.id, playhead.value))) return
  const next = tracks.value
    .flatMap((t) => t.segments.map((s) => s.start))
    .filter((s) => s > playhead.value)
    .sort((a, b) => a - b)[0]
  if (next !== undefined && next < now.value) {
    playhead.value = next
    streamAt.value = next
  }
}
// A new speed (it is in the stream) and resuming restart the streams where the playhead stands.
watch(speed, () => (streamAt.value = playhead.value))
watch(playing, (on) => {
  if (!on) return
  streamAt.value = playhead.value
  seq.value++
})
watch(mode, (m) => {
  streamAt.value = playhead.value
  if (m === 'archive') reloadRecordings()
})

// The playhead follows a drag at once; the streams follow when it rests for a moment, so a drag does
// not open a stream for every step.
let seekTimer = 0
function seek(t: number) {
  playhead.value = t
  tiles.value.forEach((x) => connect(x.channel.id, 350))
  clearTimeout(seekTimer)
  seekTimer = window.setTimeout(() => {
    seekTimer = 0
    streamAt.value = t
    seq.value++
  }, 300)
}

// While playing, the playhead waits for the video: it does not run on while the tiles that have footage
// are still starting (for up to 8 seconds), so a short clip is not cut off by the next gap skip.
let waitedMs = 0
function videoReady() {
  const due = tiles.value.filter((t) => stream(t) && hasFootage(t.channel.id, playhead.value))
  return !due.length || due.some((t) => playState(t.channel.id) === 'playing')
}
function onVisibility() {
  hidden.value = document.hidden // streams close while the tab is hidden and reopen when it shows
  if (!hidden.value) streamAt.value = playhead.value
}

// Clock: live follows wall time; archive advances the playhead while playing.
let timer = 0
let dropTimer = 0
let pollTimer = 0
let recTimer = 0
onMounted(() => {
  timer = window.setInterval(() => {
    const t = Date.now()
    const dt = Math.min(1000, t - now.value) // a throttled tab does not leap over clips
    if (mode.value === 'archive' && playing.value && !hidden.value && !seekTimer) {
      if (fake || videoReady() || (waitedMs += dt) > 8000) {
        waitedMs = 0
        playhead.value = Math.min(t, playhead.value + dt * speed.value)
        streamAt.value = playhead.value
      }
      if (playhead.value >= t) playing.value = false
      else skipGap()
    }
    now.value = t
  }, 250)
  recTimer = window.setInterval(() => mode.value === 'archive' && !hidden.value && reloadRecordings(), 30_000)
  document.addEventListener('visibilitychange', onVisibility)
  window.addEventListener('keydown', onKey)
  // Demo only: one stream breaks for a few seconds now and then, to show the reconnecting state.
  dropTimer = window.setInterval(() => mode.value === 'live' && drop('B8A44F100002/1'), 40_000)
  // With real cameras: look every 30 seconds whether one went away or came back.
  if (!fake) pollTimer = window.setInterval(pollDevices, 30_000)
})
onBeforeUnmount(() => {
  clearInterval(timer)
  clearInterval(dropTimer)
  clearInterval(pollTimer)
  clearInterval(recTimer)
  clearTimeout(seekTimer)
  clearTimeout(toastTimer)
  document.removeEventListener('visibilitychange', onVisibility)
  window.removeEventListener('keydown', onKey)
})

function onKey(e: KeyboardEvent) {
  if ((e.target as HTMLElement).closest('input, select, textarea')) return
  if (picking.value) return // the date picker handles its own keys
  if (e.key === 'ArrowRight') step(1)
  else if (e.key === 'ArrowLeft') step(-1)
  else if (e.key === ' ' && mode.value === 'archive') {
    e.preventDefault()
    playing.value = !playing.value
  } else if (e.key === 'Escape') {
    if (!menu.value && !marking.value) solo.value = null
    menu.value = false
    cancelMark()
  }
}

// Swipe left/right on the tiles changes the screen.
let touchX = 0
function touchStart(e: TouchEvent) {
  touchX = e.touches[0].clientX
}
function touchEnd(e: TouchEvent) {
  const dx = e.changedTouches[0].clientX - touchX
  if (Math.abs(dx) > 60) step(dx < 0 ? 1 : -1)
}

function setMode(m: 'live' | 'archive') {
  mode.value = m
  cancelMark()
  if (m === 'archive') playing.value = true
}

function toggle(id: string) {
  if (!marking.value) return
  selected.value = selected.value.includes(id) ? selected.value.filter((x) => x !== id) : [...selected.value, id]
}

// Rewind and fast forward: one button per jump, the biggest outermost, as in acsui. Never past now.
const JUMPS = [60, 30, 10, 5]
function skip(minutes: number) {
  seek(Math.min(now.value, playhead.value + minutes * 60_000))
}

function jump(dir: 1 | -1) {
  const starts = tracks.value.flatMap((t) => t.segments.map((s) => s.start)).sort((a, b) => a - b)
  const t = playhead.value
  const target = dir > 0 ? starts.find((s) => s > t + 1000) : [...starts].reverse().find((s) => s < t - 3000)
  if (target === undefined) return
  seek(target)
}

const p2 = (n: number) => String(n).padStart(2, '0')
const hms = (t: number) => {
  const d = new Date(t)
  return `${p2(d.getHours())}:${p2(d.getMinutes())}:${p2(d.getSeconds())}`
}
const hm = (t: number) => hms(t).slice(0, 5)
const day = (t: number) => {
  const d = new Date(t)
  return `${d.getDate()} ${d.toLocaleString('en', { month: 'short' })}`
}

const exporting = ref(false)
async function doExport() {
  if (!range.value || exporting.value) return
  const ids = selected.value.length ? selected.value : tiles.value.map((t) => t.channel.id)
  exporting.value = true
  const files = await api.exportRange(ids, range.value.from, range.value.to).catch((e) => (fail(e), null))
  if (!files) return void (exporting.value = false)
  exporting.value = false
  say(files.length ? `${files.length} ${files.length === 1 ? 'file' : 'files'} exported` : 'No recording in this range', 2200)
  cancelMark()
}

function startMark() {
  playing.value = false
  marking.value = true
  const half = span.value * 0.08
  range.value = { from: playhead.value - half, to: Math.min(now.value, playhead.value + half) }
}

function cancelMark() {
  picking.value = false
  marking.value = false
  range.value = null
  selected.value = []
}
</script>

<template>
  <div class="screen">
    <div
      class="grid"
      :class="{ archive: mode === 'archive' }"
      :style="gridStyle"
      @touchstart.passive="touchStart" @touchend.passive="touchEnd"
    >
      <VideoTile
        v-for="t in tiles" :key="t.channel.id"
        :id="t.channel.id" :name="t.channel.name"
        :style="placeStyle(t.channel.id)"
        :moving="mode === 'live' || playing"
        :note="note(t)?.text" :status="note(t)?.status" :frozen="note(t)?.frozen"
        :fit="settings.fit === 'fit'"
        :portrait="isPortrait(t.channel)"
        :aspect="t.channel.aspect"
        :selectable="mode === 'archive' && marking"
        :selected="selected.includes(t.channel.id)"
        :highlighted="mode === 'archive' && hover === t.channel.id"
        :real="!fake"
        :stream="stream(t)"
        :controls="controlsFor(t)"
        :diagnostics="settings.diagnostics"
        :at="mode === 'archive' ? playhead : undefined"
        :rate="mode === 'archive' ? speed : 1"
        :sizes="mode === 'live' && !controlsFor(t).profile ? t.channel.sizes : undefined"
        :zoomable="!ptzSource(t)"
        @state="(s) => setState(t.channel.id, s)"
        @audio="(on) => setPref(t, { audio: on })"
        @profile="(name) => setPref(t, { profile: name })"
        @pick="toggle(t.channel.id)"
        @dblclick="enlarge(t.channel.id)"
        @hover="(over) => (hover = over ? t.channel.id : null)"
      >
        <PtzControls v-if="ptzSource(t)" :device-id="t.device.id" :source="ptzSource(t)!" />
      </VideoTile>
    </div>

    <Transition name="tray">
      <div v-if="mode === 'archive'" class="tray">
        <div class="bar">
          <span class="left">
            <button ref="timeBtn" class="time tabular" aria-label="Go to date and time" aria-haspopup="dialog" :aria-expanded="picking" @click="picking = !picking">
              {{ hms(playhead) }}<small>{{ day(playhead) }}</small>
            </button>
          </span>
          <button v-for="m in JUMPS" :key="'b' + m" class="jumpbtn" type="button" :aria-label="`Back ${m} minutes`" @click="skip(-m)">
            <Icon name="rewind" /><span>{{ m }}</span>
          </button>
          <button class="pill icon ghost" aria-label="Previous clip" title="Previous clip" @click="jump(-1)"><Icon name="prev" /></button>
          <SpeedDial :playing="playing" :speed="speed" @toggle="playing = !playing" @speed="(v) => (speed = v)" />
          <button class="pill icon ghost" aria-label="Next clip" title="Next clip" @click="jump(1)"><Icon name="next" /></button>
          <button
            v-for="m in [...JUMPS].reverse()" :key="'f' + m" class="jumpbtn" type="button" :aria-label="`Forward ${m} minutes`"
            :disabled="playhead + m * 60_000 > now" @click="skip(m)"
          >
            <span>{{ m }}</span><Icon name="forward" />
          </button>
          <span class="right">
            <template v-if="marking">
              <span v-if="range" class="dim tabular">{{ hm(range.from) }} – {{ hm(range.to) }}</span>
              <button class="pill ghost" @click="cancelMark">Cancel</button>
              <button class="pill mark" :disabled="exporting || !range" @click="doExport">Export</button>
            </template>
            <button v-else class="pill" @click="startMark">Export</button>
          </span>
        </div>
        <Timeline
          v-model:range="range"
          :tracks="tracks" :center="playhead" :span="span" :marking="marking" :max="now" :highlight="hover"
          @seek="seek"
          @zoom="(s) => (span = s)"
          @hover="(id) => (hover = id)"
        />
      </div>
    </Transition>

    <template v-if="screens.length > 1">
      <div class="notch tl">
        <button class="pill icon" aria-label="Views" aria-haspopup="menu" :aria-expanded="menu" @click="menu = !menu"><Icon name="views" /></button>
      </div>
      <div v-if="menu" class="backdrop" @click="menu = false" />
      <Transition name="fade">
        <div v-if="menu" class="menu" role="menu">
          <button v-for="(s, i) in screens" :key="i" role="menuitemradio" :aria-checked="s === screen" @click="pick(i)">
            <span class="grow">{{ s.label }}</span><Icon v-if="s === screen" name="check" />
          </button>
        </div>
      </Transition>
    </template>
    <DateTimePicker v-if="picking && mode === 'archive'" :model-value="playhead" @update:model-value="seek" :max="now" :anchor="timeBtn ?? null" @close="picking = false" />
    <div class="notch tr">
      <button class="pill icon" aria-label="Configure" @click="go('config', 'devices')"><Icon name="config" /></button>
    </div>
    <div class="notch bc">
      <div class="seg" role="group" aria-label="Mode">
        <button :class="{ on: mode === 'live' }" @click="setMode('live')">Live</button>
        <button :class="{ on: mode === 'archive' }" @click="setMode('archive')">Archive</button>
      </div>
    </div>

    <Transition name="fade"><div v-if="toast" class="toast" role="status">{{ toast }}</div></Transition>
  </div>
</template>

<style scoped>
.grid { flex: 1; min-height: 0; display: grid; gap: 4px; padding: var(--gap); }
.grid.archive { padding-bottom: 0; }
/* Live: the tiles end above the Live / Archive switch, so no tile's controls sit under it. */
.grid:not(.archive) { padding-bottom: 68px; }
.tray { flex: none; display: flex; flex-direction: column; gap: 6px; padding: 10px 16px 68px; }
.tray .bar { display: flex; align-items: center; gap: 12px; }
/* Time on the left, controls in the middle, export on the right. The two sides are equally wide, so the controls stay centred. */
.left { flex: 1; min-width: 0; white-space: nowrap; }
.time { height: 44px; margin-left: -12px; padding: 0 12px; border-radius: 22px; font-size: 17px; font-weight: 600; transition: background 0.15s; }
.time:hover, .time[aria-expanded='true'] { background: var(--surface); }
.time small { margin-left: 10px; font-size: 13px; font-weight: 400; color: var(--sec); }
.right { flex: 1; display: flex; align-items: center; justify-content: flex-end; gap: 12px; min-height: 44px; }
.pill.ghost { background: none; }
.pill.ghost:disabled { opacity: 0.35; }
/* How far rewind and fast forward jump: a small drop-down beside them. */
.pill.ghost:hover { background: var(--surface); }
.pill.white, .pill.white:hover:not(:disabled) { background: var(--on-bg); color: var(--on-fg); }
.toast {
  position: absolute; top: 20px; left: 50%; transform: translateX(-50%); z-index: 6; padding: 8px 16px; border-radius: 18px;
  background: rgba(44, 44, 46, 0.9); color: #fff; backdrop-filter: blur(20px); font-size: 13px; font-weight: 600; pointer-events: none;
}
.backdrop { position: absolute; inset: 0; z-index: 6; }
.menu {
  position: absolute; top: 66px; left: var(--gap); z-index: 7; min-width: 220px; max-height: 60vh; overflow-y: auto; padding: 6px;
  border-radius: var(--r); background: var(--surface); box-shadow: 0 12px 40px rgba(0, 0, 0, 0.45);
}
.menu button { display: flex; align-items: center; gap: 12px; width: 100%; min-height: 40px; padding: 0 12px; border-radius: 9px; text-align: left; }
.menu button:hover { background: var(--surface-hover); }
/* Clipped only while it slides; at rest the speed label above the dial must be able to show. */
.tray-enter-active, .tray-leave-active { transition: max-height 0.35s cubic-bezier(0.22, 1, 0.36, 1), opacity 0.25s; max-height: 320px; overflow: hidden; }
/* Jump buttons: rewind / fast forward icon with the minutes, quiet until pointed at. */
.jumpbtn {
  display: inline-flex; align-items: center; gap: 2px; height: 36px; padding: 0 8px; border-radius: 18px; color: var(--sec);
  font-size: 12px; font-weight: 600; font-variant-numeric: tabular-nums; transition: background 0.12s, color 0.12s;
}
.jumpbtn :deep(svg) { width: 18px; height: 18px; }
.jumpbtn:hover:not(:disabled) { background: var(--surface); color: var(--text); }
.jumpbtn:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
.jumpbtn:disabled { opacity: 0.3; }
.tray-enter-from, .tray-leave-to { max-height: 0; opacity: 0; padding-top: 0; padding-bottom: 0; }
.fade-enter-active, .fade-leave-active { transition: opacity 0.2s; }
.fade-enter-from, .fade-leave-to { opacity: 0; }
</style>
