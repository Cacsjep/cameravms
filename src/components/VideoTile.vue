<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { PlayState } from '../player'
import { hueOf } from '../hue'
import Icon from './Icon.vue'

// Stand-in for the real player: an animated placeholder so layout, states and timing can be judged.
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
  selected?: boolean
  highlighted?: boolean
  selectable?: boolean
  /**
   * Real video: where to connect and what to ask for. Without it the pane shows the animated stand-in.
   * `offset` is the start inside a recording in seconds; `paused` stops the stream but keeps the last picture.
   */
  stream?: { ws: string; rtsp: string; offset?: number; paused?: boolean }
}>()

const emit = defineEmits<{ pick: []; hover: [over: boolean]; state: [state: PlayState] }>()

// ---- Real player: connect, report state, and reconnect on its own with growing pauses ----
const video = ref<HTMLVideoElement>()
const waits = [1, 2, 5, 10, 30]
let stop: (() => void) | undefined
let run = 0
let attempt = 0
let timer = 0

function close() {
  run++
  clearTimeout(timer)
  stop?.()
  stop = undefined
}

function again() {
  close()
  emit('state', 'reconnecting')
  timer = window.setTimeout(start, waits[Math.min(attempt++, waits.length - 1)] * 1000)
}

function start() {
  close()
  const s = props.stream
  if (!s || s.paused || !video.value) return
  emit('state', attempt ? 'reconnecting' : 'connecting')
  const mine = run
  import('../video')
    .then(({ play }) => {
      if (mine !== run || !video.value) return
      stop = play(video.value, s.ws, s.rtsp, s.offset, (event) => {
        if (mine !== run) return
        if (event === 'closed') return again()
        attempt = 0
        emit('state', 'playing')
      })
    })
    .catch(() => mine === run && again())
}

watch(
  () => (props.stream ? [props.stream.ws, props.stream.rtsp, props.stream.offset, props.stream.paused].join('|') : ''),
  () => {
    attempt = 0
    start()
  },
)
onMounted(start)
onBeforeUnmount(close)

const seed = computed(() => hueOf(props.id))

</script>

<template>
  <component
    :is="selectable ? 'button' : 'div'"
    class="tile"
    :class="{ selected, highlighted, empty: !!note && !frozen, frozen }"
    :style="{ '--h': seed, '--dur': 14 + (seed % 9) + 's', '--ar': portrait ? 9 / 16 : 16 / 9 }"
    :aria-pressed="selectable ? !!selected : undefined"
    @click="selectable && emit('pick')"
    @pointerenter="emit('hover', true)"
    @pointerleave="emit('hover', false)"
  >
    <span v-if="stream" class="box" :class="{ hidden: !!note && !frozen }" aria-hidden="true"><video ref="video" class="feed real" :class="{ fit }" muted playsinline /></span>
    <span v-else-if="!note || frozen" class="box" aria-hidden="true"><span class="feed" :class="{ paused: !moving || frozen, fit }"><i /><i /></span></span>
    <span class="name">{{ name }}</span>
    <span v-if="note" class="meta" :class="status" role="status">
      <Icon v-if="status === 'loading'" name="spinner" class="spin" /><Icon v-else-if="status === 'warn'" name="warn" />{{ note }}
    </span>
  </component>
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
</style>
