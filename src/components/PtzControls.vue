<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { api } from '../api'
import type { PtzCommand, PtzInfo } from '../api/types'
import { fail } from '../store'
import Icon from './Icon.vue'

// PTZ over a live video pane: a round pad to pan and tilt (press and hold), zoom in and out, home and the
// camera's presets. It anchors itself bottom left inside the pane, which must be positioned.
//
// The camera blocks a client that sends the same request more than about four times in 30 seconds, so a
// held button sends one move when it is pressed and one stop when it is let go, never a stream. The
// backend adds a safety timeout to the move, so a camera whose stop never comes still stops by itself.
const props = defineProps<{ deviceId: string; source: string }>()

/** Pan and tilt speed of the pad, of 100. */
const SPEED = 50
/** Zoom steps per click, of 9999 from wide to tele. */
const ZOOM_STEP = 1000

type Dir = 'up' | 'down' | 'left' | 'right'
const speeds: Record<Dir, [number, number]> = { up: [0, SPEED], down: [0, -SPEED], left: [-SPEED, 0], right: [SPEED, 0] }
const keys: Record<string, Dir> = { ArrowUp: 'up', ArrowDown: 'down', ArrowLeft: 'left', ArrowRight: 'right' }

const info = ref<PtzInfo | null>(null)
const held = ref<Dir | null>(null)
const menu = ref(false)
const root = ref<HTMLElement>()
const channel = computed(() => Number(props.source) || 1)
const any = computed(() => !!info.value && (info.value.move || info.value.zoom || info.value.home || info.value.presets.length > 0))

// Commands go out one after the other, so a stop never overtakes its move.
let queue: Promise<unknown> = Promise.resolve()
function send(command: PtzCommand, device = props.deviceId) {
  const next = queue.then(() => api.ptz(device, command))
  queue = next.catch(() => undefined)
  next.catch(fail)
}

function start(dir: Dir) {
  if (held.value || !info.value?.move) return
  held.value = dir
  menu.value = false
  const [pan, tilt] = speeds[dir]
  send({ channel: channel.value, action: 'move', pan, tilt })
}

// Always sent after a move, whatever ended the hold: release, leaving the button, a lost pointer or focus.
function stop(device = props.deviceId, ch = channel.value) {
  if (!held.value) return
  held.value = null
  send({ channel: ch, action: 'stop' }, device)
}

function zoom(sign: 1 | -1) {
  if (info.value?.zoom) send({ channel: channel.value, action: 'zoom', zoom: sign * ZOOM_STEP })
}
function home() {
  if (info.value?.home) send({ channel: channel.value, action: 'home' })
}
function preset(name: string) {
  menu.value = false
  send({ channel: channel.value, action: 'preset', preset: name })
}

function down(e: PointerEvent, dir: Dir) {
  if (e.pointerType === 'mouse' && e.button !== 0) return
  e.preventDefault() // no text selection or touch scrolling while held
  ;(e.currentTarget as HTMLElement).focus({ preventScroll: true })
  start(dir)
}

// Arrow keys move while held, + and − zoom, Home goes home; only while the controls have the focus.
function keydown(e: KeyboardEvent) {
  const dir = keys[e.key]
  if (dir) {
    e.preventDefault()
    e.stopPropagation()
    if (!e.repeat) start(dir)
  } else if (e.key === '+' || e.key === '=') {
    e.preventDefault()
    e.stopPropagation()
    if (!e.repeat) zoom(1)
  } else if (e.key === '-' || e.key === '_') {
    e.preventDefault()
    e.stopPropagation()
    if (!e.repeat) zoom(-1)
  } else if (e.key === 'Home') {
    e.preventDefault()
    e.stopPropagation()
    if (!e.repeat) home()
  } else if (e.key === 'Escape' && menu.value) {
    e.stopPropagation()
    menu.value = false
  }
}
function keyup(e: KeyboardEvent) {
  const dir = keys[e.key]
  if (dir) {
    e.stopPropagation()
    if (held.value === dir) stop()
  }
}
function focusout(e: FocusEvent) {
  if (!root.value?.contains(e.relatedTarget as Node | null)) {
    stop()
    menu.value = false
  }
}

const stopAll = () => stop()
const hidden = () => document.visibilityState === 'hidden' && stop()
const outside = (e: PointerEvent) => menu.value && !root.value?.contains(e.target as Node) && (menu.value = false)
onMounted(() => {
  window.addEventListener('blur', stopAll)
  window.addEventListener('pagehide', stopAll)
  document.addEventListener('visibilitychange', hidden)
  document.addEventListener('pointerdown', outside, true)
})
onBeforeUnmount(() => {
  stop()
  window.removeEventListener('blur', stopAll)
  window.removeEventListener('pagehide', stopAll)
  document.removeEventListener('visibilitychange', hidden)
  document.removeEventListener('pointerdown', outside, true)
})

// What the channel offers; another channel stops the old one first.
let asked = 0
watch(
  () => [props.deviceId, channel.value] as const,
  (_, old) => {
    if (old) stop(old[0], old[1])
    menu.value = false
    info.value = null
    const mine = ++asked
    api.ptzInfo(props.deviceId, channel.value).then(
      (i) => mine === asked && (info.value = i),
      (e) => mine === asked && fail(e),
    )
  },
  { immediate: true },
)
</script>

<template>
  <div
    v-if="any"
    ref="root"
    class="ptz"
    :class="{ active: !!held || menu }"
    role="group"
    aria-label="Pan, tilt and zoom"
    @click.stop
    @dblclick.stop
    @pointerdown.stop
    @pointerup.stop
    @contextmenu.prevent
    @keydown="keydown"
    @keyup="keyup"
    @focusout="focusout"
  >
    <div v-if="info!.move || info!.home" class="pad">
      <template v-if="info!.move">
        <button
          v-for="d in (['up', 'right', 'down', 'left'] as Dir[])"
          :key="d"
          class="dir"
          :class="[d, { on: held === d }]"
          type="button"
          :aria-label="{ up: 'Tilt up', down: 'Tilt down', left: 'Pan left', right: 'Pan right' }[d]"
          :aria-pressed="held === d"
          @pointerdown="down($event, d)"
          @pointerup="stop()"
          @pointerleave="stop()"
          @pointercancel="stop()"
        >
          <Icon name="up" :size="20" />
        </button>
      </template>
      <button v-if="info!.home" class="mid" type="button" aria-label="Home position" title="Home position" @click="home">
        <Icon name="home" :size="18" />
      </button>
    </div>
    <div v-if="info!.zoom || info!.presets.length" class="side">
      <template v-if="info!.zoom">
        <button class="rb" type="button" aria-label="Zoom in" title="Zoom in" @click="zoom(1)"><Icon name="zoom-in" :size="18" /></button>
        <button class="rb" type="button" aria-label="Zoom out" title="Zoom out" @click="zoom(-1)"><Icon name="zoom-out" :size="18" /></button>
      </template>
      <span v-if="info!.presets.length" class="presets">
        <button class="rb" :class="{ on: menu }" type="button" aria-label="Presets" title="Presets" aria-haspopup="menu" :aria-expanded="menu" @click="menu = !menu">
          <Icon name="preset" :size="18" />
        </button>
        <span v-if="menu" class="menu" role="menu" aria-label="Presets">
          <span class="head">Presets</span>
          <button v-for="p in info!.presets" :key="p" role="menuitem" type="button" @click="preset(p)"><span>{{ p }}</span></button>
        </span>
      </span>
    </div>
  </div>
</template>

<style scoped>
/* Bottom left in the pane, on a dark plate like the pane's other controls; quiet until used. */
.ptz {
  position: absolute; left: 10px; bottom: 10px; z-index: 3; display: flex; align-items: flex-end; gap: 6px;
  color: #fff; opacity: 0.7; transition: opacity 0.15s; touch-action: none; user-select: none; -webkit-user-select: none;
}
.ptz:hover, .ptz:focus-within, .ptz.active { opacity: 1; }
.pad { position: relative; width: 96px; height: 96px; border-radius: 50%; background: rgba(0, 0, 0, 0.6); }
.dir, .mid, .rb { display: grid; place-items: center; color: inherit; border-radius: 50%; transition: background 0.12s, color 0.12s; }
.dir { position: absolute; width: 32px; height: 32px; }
.dir.up { top: 2px; left: 32px; }
.dir.right { right: 2px; top: 32px; transform: rotate(90deg); }
.dir.down { bottom: 2px; left: 32px; transform: rotate(180deg); }
.dir.left { left: 2px; top: 32px; transform: rotate(270deg); }
.mid { position: absolute; left: 32px; top: 32px; width: 32px; height: 32px; }
.side { display: flex; flex-direction: column; gap: 2px; padding: 3px; border-radius: 19px; background: rgba(0, 0, 0, 0.6); }
.rb { width: 30px; height: 30px; }
.dir:hover, .mid:hover, .rb:hover { background: rgba(255, 255, 255, 0.14); }
.dir.on, .rb.on { color: var(--yellow); background: rgba(255, 255, 255, 0.14); }
.dir:focus-visible, .mid:focus-visible, .rb:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
.presets { position: relative; }
.menu {
  position: absolute; left: calc(100% + 8px); bottom: 0; min-width: 170px; max-height: 220px; overflow-y: auto; padding: 5px; border-radius: 14px;
  display: flex; flex-direction: column; background: var(--surface); color: var(--text); box-shadow: 0 0 0 1px var(--sep);
  font-size: 13px; text-align: left;
}
.head { padding: 6px 10px 4px; color: var(--sec); font-size: 11px; }
.menu button { display: flex; align-items: center; min-height: 34px; padding: 0 10px; border-radius: 9px; }
.menu button:hover, .menu button:focus-visible { background: var(--surface-hover); outline: none; }
.menu button span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
</style>
