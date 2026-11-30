import { reactive } from 'vue'
import { fake } from './api'

/**
 * What a video pane is doing. The real player (media-stream-library over the backend's WebSocket relay)
 * reports the same three states; this stand-in only plays them out on timers.
 * connecting = first picture not there yet, playing = picture running,
 * reconnecting = the stream broke and the pane is trying again (last picture stays, dimmed).
 */
/** unsupported: the camera sends a codec the browser cannot play (H.265, AV1); not retried. */
export type PlayState = 'connecting' | 'playing' | 'reconnecting' | 'unsupported'

const states = reactive<Record<string, PlayState>>({})
const timers: Record<string, number> = {}

export const playState = (id: string): PlayState => states[id] ?? 'connecting'

/** (Re)starts a pane's stream, as on first show, after a seek or after switching Live / Archive. */
/** The real player reports its own state through this. */
export function setState(id: string, s: PlayState) {
  states[id] = s
}

export function connect(id: string, ms = 500 + ((id.charCodeAt(id.length - 1) * 137) % 700)) {
  if (!fake) return // the real player says when it is connecting

  if (states[id] !== 'connecting') states[id] = 'connecting'
  clearTimeout(timers[id])
  timers[id] = window.setTimeout(() => (states[id] = 'playing'), ms)
}

/** Demo only: breaks a running stream for a few seconds, to show the reconnecting state. */
export function drop(id: string, ms = 5000) {
  if (!fake || states[id] !== 'playing') return
  states[id] = 'reconnecting'
  clearTimeout(timers[id])
  timers[id] = window.setTimeout(() => (states[id] = 'playing'), ms)
}
