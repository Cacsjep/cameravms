// The real player: RTSP over the host's WebSocket relay, played with Media Source Extensions.
// Kept in its own file so the fake-data UI never loads the library.
// @ts-ignore -- the package ships its own types; this keeps the type check independent of its version
import { pipelines } from 'media-stream-library'

/** What the diagnostics overlay shows. */
export interface StreamStats {
  width: number
  height: number
  fps: number
  kbps: number
  codec: string
}

export interface Player {
  stop(): void
  stats(): StreamStats
}

/** "H.264 High 4.1" from an SDP video media description. */
function describeCodec(media: any): string {
  const name = String(media?.rtpmap?.encodingName ?? '').toUpperCase()
  if (name !== 'H264') return name || ''
  const id = String(media?.fmtp?.parameters?.['profile-level-id'] ?? '')
  const profile = { '42': 'Baseline', '4d': 'Main', '58': 'Extended', '64': 'High' }[id.slice(0, 2).toLowerCase()] ?? ''
  const level = parseInt(id.slice(4, 6), 16)
  return ['H.264', profile, level ? (level / 10).toFixed(1).replace(/\.0$/, '') : ''].filter(Boolean).join(' ')
}

/**
 * Starts playing into a video element. `offset` is where to start inside a recording, in seconds.
 * `on` is told when the picture plays, when a recording has played to its end ('ended'), and when the
 * stream broke ('closed'). Returns the running player.
 *
 * The library never starts the element itself, and it sets the element's source only once the first
 * frames arrive; on an element that played before, that resets it to paused. So the element autoplays
 * (it is muted unless sound was turned on, which is a user gesture) and is played again when the new
 * source opens.
 */
export function play(
  el: HTMLVideoElement,
  ws: string,
  rtsp: string,
  offset: number | undefined,
  on: (event: 'playing' | 'ended' | 'closed' | 'unsupported') => void,
  scale = 1,
): Player {
  let done = false
  const report = (event: 'playing' | 'ended' | 'closed' | 'unsupported') => {
    if (!done) on(event)
  }
  const closed = () => report('closed')

  el.autoplay = true
  // A recording at another speed: the camera is asked to send it at that speed (ONVIF replay "Scale").
  const headers = scale !== 1 ? { PLAY: { Scale: String(scale) } } : undefined
  const pipeline = new pipelines.Html5VideoPipeline({ ws: { uri: ws }, rtsp: { uri: rtsp, headers }, mediaElement: el })
  let codec = ''
  let bytes = 0
  pipeline.onSdp = (sdp: any) => {
    const video = sdp?.media?.find((m: any) => m.type === 'video')
    codec = describeCodec(video)
    const name = String(video?.rtpmap?.encodingName ?? '').toUpperCase()
    if (video && name && name !== 'H264') report('unsupported') // MSE here plays H.264 only
  }
  // Played as soon as the source opens. A browser that refuses sound before any click (a remembered
  // "sound on") gets the picture without sound instead of a stream that never starts.
  const start = () =>
    el.play().catch((e) => {
      if (e?.name === 'NotAllowedError' && !el.muted) {
        el.muted = true
        el.play().catch(() => undefined)
      }
    })
  pipeline.onSourceOpen = start
  pipeline.onServerClose = closed
  if (pipeline.rtsp) pipeline.rtsp.onError = closed
  pipeline.ready
    .then(() => {
      // Stopped while the socket was opening: close it now, or it streams on unseen.
      if (done) return pipeline.close()
      ;(pipeline as any)._src?.incoming?.on?.('data', (m: any) => (bytes += m?.data?.length ?? 0))
      pipeline.rtsp.play(offset ?? 0)
    })
    .catch(closed)

  const playing = () => report('playing')
  const ended = () => report('ended')
  el.addEventListener('playing', playing)
  el.addEventListener('ended', ended)

  // A stream that stops delivering without closing: no progress for 10 seconds counts as broken.
  // A recording that played to its end is not broken, and a paused element is played again.
  let last = el.currentTime
  let idle = 0
  const watchdog = window.setInterval(() => {
    if (el.ended) return
    if (el.paused && el.readyState >= 2) start()
    if (el.currentTime !== last) {
      last = el.currentTime
      idle = 0
    } else if (++idle >= 5) closed()
  }, 2000)

  // Frame rate and bitrate over the last second.
  let fps = 0
  let kbps = 0
  let sample = { t: performance.now(), bytes: 0, frames: 0 }
  const meter = window.setInterval(() => {
    const t = performance.now()
    const frames = el.getVideoPlaybackQuality?.().totalVideoFrames ?? 0
    const dt = (t - sample.t) / 1000
    if (dt > 0) {
      fps = Math.max(0, (frames - sample.frames) / dt)
      kbps = Math.max(0, ((bytes - sample.bytes) * 8) / 1000 / dt)
    }
    sample = { t, bytes, frames }
  }, 1000)

  return {
    stop() {
      done = true
      clearInterval(watchdog)
      clearInterval(meter)
      el.removeEventListener('playing', playing)
      el.removeEventListener('ended', ended)
      try {
        pipeline.close() // before the socket is open this closes nothing; ready.then() closes it then
      } catch {
        // already closed
      }
    },
    stats: () => ({ width: el.videoWidth, height: el.videoHeight, fps, kbps, codec }),
  }
}
