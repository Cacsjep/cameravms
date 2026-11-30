import { computed, reactive } from 'vue'
import { api, type AppSettings, type Channel, type ClockState, type Condition, type Device, type Disk, type Rule, type Segment, type View } from './api'

export const store = reactive({
  ready: false,
  role: 'admin' as 'admin' | 'operator',
  devices: [] as Device[],
  views: [] as View[],
  app: { verifyHttps: false } as AppSettings,
  /** The last action that failed, in plain words. Shown as a toast. */
  failure: '',
  recordings: {} as Record<string, Segment[]>,
  /** Clock offsets by device id, refreshed every 10 seconds. */
  clocks: {} as Record<string, ClockState>,
  /** A rule being edited, kept while the user leaves the editor to create a stream profile. */
  ruleDraft: null as { deviceId: string; rule: Rule } | null,
})

/** Seconds of clock difference that make a camera's recordings sit at the wrong place on the timeline. */
export const CLOCK_LIMIT = 2

/** One sentence about a camera whose clock is off, or '' when it is fine. */
export function clockProblem(id: string): string {
  const c = store.clocks[id]
  if (!c || c.error || Math.abs(c.offsetSeconds) <= CLOCK_LIMIT) return ''
  const s = Math.round(Math.abs(c.offsetSeconds))
  return `Clock is ${s} s ${c.offsetSeconds > 0 ? 'ahead of' : 'behind'} the host camera. Recordings show at the wrong time; set up NTP on the camera`
}

/** Polls the clock check while the app is open. */
export function watchClocks() {
  const poll = () =>
    api.clocks().then(
      (c) => (store.clocks = c),
      () => undefined,
    )
  poll()
  window.setInterval(poll, 10_000)
}

/** Shows a failed action to the user: one sentence in a toast, gone after a few seconds. */
let failTimer = 0
export function fail(e: unknown) {
  store.failure = (e instanceof Error && e.message) || 'That did not work. Try again'
  clearTimeout(failTimer)
  failTimer = window.setTimeout(() => (store.failure = ''), 7000)
}

export async function refresh() {
  const [devices, views, app] = await Promise.all([api.listDevices(), api.listViews(), api.getSettings()])
  store.app = app
  store.devices = devices
  store.views = views
  store.recordings = {}
  store.ready = true
}

/** Re-reads the cameras' state without touching anything else; the viewing page does this now and then. */
export async function pollDevices() {
  try {
    store.devices = await api.listDevices()
  } catch {
    // The host itself did not answer; the panes show their own state.
  }
}

/** Reads a channel's recordings. A failed read keeps what was there; one that never worked is read again. */
export async function loadRecordings(channelId: string, force = false) {
  if (!force && store.recordings[channelId]) return
  try {
    store.recordings[channelId] = await api.recordings(channelId)
  } catch {
    if (store.recordings[channelId]) return
    store.recordings[channelId] = []
    setTimeout(() => delete store.recordings[channelId], 0) // shown empty now, read again next time
  }
}

/** Where a recording ends: now for one that is still being written. */
export const segEnd = (s: Segment) => (s.open ? Math.max(s.end, Date.now()) : s.end)

export interface Tile {
  channel: Channel
  device: Device
}

export const allTiles = computed<Tile[]>(() =>
  store.devices.flatMap((device) => device.channels.map((channel) => ({ channel, device }))),
)

/** True for cameras rotated by 90 or 270 degrees. */
/** Width / height of a channel's upright picture: the camera's own size, else 16:9 turned by rotation. */
export const aspectOf = (c: Channel) => c.aspect || (c.rotation % 180 !== 0 ? 9 / 16 : 16 / 9)
export const isPortrait = (c: Channel) => aspectOf(c) < 1

/** 119100000000 -> "119.1 GB". Decimal units, as cameras and card makers use them. */
export function bytes(n: number): string {
  if (n >= 1e12) return (n / 1e12).toFixed(n >= 1e13 ? 0 : 1).replace(/\.0$/, '') + ' TB'
  return (n / 1e9).toFixed(1).replace(/\.0$/, '') + ' GB'
}

const usableStates: Disk['status'][] = ['ok', 'full']
/** True when the camera can record to this storage. */
export const usable = (d: Disk) => usableStates.includes(d.status)
/** Why a storage cannot be used, as a short label. Empty when it can. */
export function diskProblem(d: Disk): string {
  if (usable(d)) return ''
  const share = d.id !== 'SD_DISK'
  const what = share ? 'Network share' : 'SD card'
  const why = { missing: share ? 'not connected' : 'not inserted', unmounted: 'not mounted', unformatted: 'not formatted', locked: 'write-protected', failed: 'failed' }[d.status as 'missing']
  return `${what} ${why}`
}
/**
 * The storages worth showing for a camera. An empty SD card slot is left out when the camera records to
 * another storage (a network share): that is a normal setup, not a fault. A disconnected share still shows.
 */
export function shownDisks(d: Device): Disk[] {
  const other = d.disks.some(usable)
  return d.disks.filter((x) => !(other && x.id === 'SD_DISK' && x.status === 'missing'))
}
/** A camera problem as the few words that fit in a video pane. */
export function deviceProblem(d: Device): string {
  if (d.reachable) return ''
  return { offline: 'Camera unreachable', auth: 'Wrong user or password', certificate: 'Certificate changed', firmware: 'AXIS OS too old' }[d.problem ?? 'offline']
}

export const freePercent = (d: Disk) => (d.totalBytes ? Math.round((d.freeBytes / d.totalBytes) * 100) : 0)

export const actionLabel: Record<Rule['action'], string> = {
  record: 'Record video',
  'record-while-active': 'Record while the rule is active',
}

/** A condition by its id (event topic). A topic the camera does not list any more keeps a readable name. */
export function conditionOf(d: Device, id: string): Condition {
  return (
    d.conditions.find((c) => c.id === id) ?? {
      id,
      label: id.split('/').map((p) => p.slice(p.indexOf(':') + 1)).slice(1).join(' · ') || id,
      group: id.split('/')[0].slice(id.indexOf(':') + 1),
      stateful: true,
    }
  )
}

/**
 * The camera a rule records, as the Devices page names it: '' on a one-channel camera, and
 * "Camera N (not shown)" for a view area that is not a channel here (disabled, for example).
 */
export function channelLabel(d: Device, id: string): string {
  const c = d.channels.find((x) => x.id === id)
  if (c) return d.channels.length > 1 ? c.name : ''
  return `Camera ${id.split('/')[1] ?? '?'} (not shown)`
}

/** A recording rule broken into the columns the Devices page shows. */
export function ruleParts(d: Device, r: Rule) {
  const p = d.streamProfiles.find((x) => x.name === r.streamProfile)
  return {
    condition: conditionOf(d, r.condition).label,
    action: actionLabel[r.action],
    storage: r.storage,
    camera: channelLabel(d, r.channel),
    stream: p ? `${p.name} (${p.codec}, ${p.resolution.split('×')[1]}p, ${p.fps} fps)` : 'Default stream',
    buffers: r.action === 'record' ? `${r.prebuffer} s before, ${r.postbuffer} s after` : r.prebuffer ? `${r.prebuffer} s before` : '',
  }
}

/** One line that says everything about a recording rule, for narrow screens. */
export function ruleLine(d: Device, r: Rule): string {
  return Object.values(ruleParts(d, r)).filter(Boolean).join(' · ')
}
