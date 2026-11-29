import { computed, reactive } from 'vue'
import { api, type AppSettings, type Channel, type Device, type Disk, type Rule, type Segment, type View } from './api'

export const store = reactive({
  ready: false,
  role: 'admin' as 'admin' | 'operator',
  devices: [] as Device[],
  views: [] as View[],
  app: { verifyHttps: false } as AppSettings,
  /** The last action that failed, in plain words. Shown as a toast. */
  failure: '',
  recordings: {} as Record<string, Segment[]>,
  /** A rule being edited, kept while the user leaves the editor to create a stream profile. */
  ruleDraft: null as { deviceId: string; rule: Rule } | null,
})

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

export async function loadRecordings(channelId: string, force = false) {
  if (!force && store.recordings[channelId]) return
  store.recordings[channelId] = await api.recordings(channelId).catch(() => [])
}

export interface Tile {
  channel: Channel
  device: Device
}

export const allTiles = computed<Tile[]>(() =>
  store.devices.flatMap((device) => device.channels.map((channel) => ({ channel, device }))),
)

/** True for cameras rotated by 90 or 270 degrees. */
export const isPortrait = (c: Channel) => c.rotation % 180 !== 0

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

/** A recording rule broken into the columns the Devices page shows. */
export function ruleParts(d: Device, r: Rule) {
  const p = d.streamProfiles.find((x) => x.name === r.streamProfile)
  return {
    condition: r.condition,
    action: actionLabel[r.action],
    storage: r.storage,
    camera: d.channels.length > 1 ? (d.channels.find((c) => c.id === r.channel)?.name ?? r.channel) : '',
    stream: p ? `${p.name} (${p.codec}, ${p.resolution.split('×')[1]}p, ${p.fps} fps)` : 'Default stream',
    buffers: r.action === 'record' ? `${r.prebuffer} s before, ${r.postbuffer} s after` : r.prebuffer ? `${r.prebuffer} s before` : '',
  }
}

/** One line that says everything about a recording rule, for narrow screens. */
export function ruleLine(d: Device, r: Rule): string {
  return Object.values(ruleParts(d, r)).filter(Boolean).join(' · ')
}
