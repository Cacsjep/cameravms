// The real player: RTSP over the host's WebSocket relay, played with Media Source Extensions.
// Kept in its own file so the fake-data UI never loads the library.
// @ts-ignore -- the package ships its own types; this keeps the type check independent of its version
import { pipelines } from 'media-stream-library'

/**
 * Starts playing into a video element. `offset` is where to start inside a recording, in seconds.
 * `on` is told when the first picture plays and when the stream ends or stalls. Returns a function that stops it.
 */
export function play(el: HTMLVideoElement, ws: string, rtsp: string, offset: number | undefined, on: (event: 'playing' | 'closed') => void): () => void {
  let done = false
  const closed = () => {
    if (!done) on('closed')
  }
  const pipeline = new pipelines.Html5VideoPipeline({ ws: { uri: ws }, rtsp: { uri: rtsp }, mediaElement: el })
  pipeline.onServerClose = closed
  pipeline.ready.then(() => pipeline.rtsp.play(offset ?? 0)).catch(closed)

  const playing = () => on('playing')
  el.addEventListener('playing', playing)
  el.play().catch(() => undefined)

  // A stream that stops delivering without closing: no progress for 10 seconds counts as broken.
  let last = el.currentTime
  let idle = 0
  const watchdog = window.setInterval(() => {
    if (el.currentTime !== last) {
      last = el.currentTime
      idle = 0
    } else if (++idle >= 5) closed()
  }, 2000)

  return () => {
    done = true
    clearInterval(watchdog)
    el.removeEventListener('playing', playing)
    try {
      pipeline.close()
    } catch {
      // already closed
    }
  }
}
