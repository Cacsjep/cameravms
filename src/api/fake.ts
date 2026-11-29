import type { Api, Device, Found, Rule, Segment, StreamProfile, VerifyResult, View, AppSettings } from './types'

// In-memory fake backend. Swap for the real client in ./index.ts when the Go backend exists.

const MIN = 60_000
const HOUR = 60 * MIN
const DAY = 24 * HOUR

const wait = (ms: number) => new Promise<void>((r) => setTimeout(r, ms))
const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v))

const CONDITIONS = [
  'Schedule: Always',
  'Schedule: Nights',
  'Motion detection',
  'Object Analytics: Scenario 1',
  'Digital input 1',
  'Tampering',
]

let nextRule = 100

function rule(over: Partial<Rule> & Pick<Rule, 'name' | 'channel'>): Rule {
  return {
    id: 'r' + nextRule++,
    enabled: true,
    condition: 'Motion detection',
    action: 'record',
    storage: 'SD card 1',
    streamProfile: '',
    prebuffer: 3,
    postbuffer: 8,
    ...over,
  }
}

const recordingProfile: StreamProfile = { name: 'Recording', codec: 'H.264', resolution: '1920×1080', fps: 15 }

const devices: Device[] = [
  {
    id: 'B8A44F100001', name: 'Gate north', model: 'P3268-LVE', address: '192.168.1.21', user: '', local: true,
    reachable: true, firmware: '12.6.85', disks: [{ id: 'SD_DISK', name: 'SD card 1', totalBytes: 119100000000, freeBytes: 73842000000, retentionDays: 14, status: 'ok' }], conditions: CONDITIONS,
    streamProfiles: [clone(recordingProfile)],
    channels: [{ id: 'B8A44F100001/1', name: 'Gate north', rotation: 0 }],
    rules: [
      rule({ name: 'Continuous', channel: 'B8A44F100001/1', condition: 'Schedule: Always', action: 'record-while-active', streamProfile: 'Recording', prebuffer: 0, postbuffer: 0 }),
    ],
  },
  {
    id: 'B8A44F100002', name: 'Loading dock', model: 'Q1656-LE', address: '192.168.1.22', user: 'mvms', local: false,
    reachable: true, firmware: '12.6.85', disks: [{ id: 'SD_DISK', name: 'SD card 1', totalBytes: 256000000000, freeBytes: 97280000000, retentionDays: 30, status: 'ok' }], conditions: [...CONDITIONS, 'Object Analytics: Dock line crossing'],
    streamProfiles: [],
    channels: [{ id: 'B8A44F100002/1', name: 'Loading dock', rotation: 0 }],
    rules: [
      rule({ name: 'Motion', channel: 'B8A44F100002/1' }),
      rule({ name: 'Dock line', channel: 'B8A44F100002/1', condition: 'Object Analytics: Dock line crossing', prebuffer: 5, postbuffer: 20, enabled: false }),
    ],
  },
  {
    id: 'B8A44F100003', name: 'Warehouse 4-sensor', model: 'P3738-PLE', address: '192.168.1.23', user: 'mvms', local: false,
    reachable: true, firmware: '12.5.56', disks: [{ id: 'SD_DISK', name: 'SD card 1', totalBytes: 110700000000, freeBytes: 109593000000, retentionDays: 0, status: 'ok' }, { id: 'NetworkShare', name: 'Network share', totalBytes: 4000000000000, freeBytes: 2840000000000, retentionDays: 30, status: 'ok' }], conditions: CONDITIONS,
    streamProfiles: [clone(recordingProfile), { name: 'Low', codec: 'H.265', resolution: '1280×720', fps: 10 }],
    channels: [1, 2, 3, 4].map((n) => ({ id: `B8A44F100003/${n}`, name: `Warehouse · View ${n}`, rotation: 0 as const })),
    rules: [1, 2, 3, 4].map((n) =>
      rule({ name: `View ${n} continuous`, channel: `B8A44F100003/${n}`, condition: 'Schedule: Always', action: 'record-while-active', storage: 'Network share', streamProfile: n > 2 ? 'Low' : 'Recording', prebuffer: 0, postbuffer: 0 }),
    ),
  },
  {
    id: 'B8A44F100004', name: 'Parking east', model: 'M3216-LVE', address: '192.168.1.24', user: 'mvms', local: false,
    reachable: true, firmware: '12.6.85', disks: [{ id: 'SD_DISK', name: 'SD card 1', totalBytes: 0, freeBytes: 0, retentionDays: 0, status: 'missing' }], conditions: CONDITIONS, streamProfiles: [],
    channels: [{ id: 'B8A44F100004/1', name: 'Parking east', rotation: 90 }],
    rules: [],
  },
  {
    id: 'B8A44F100005', name: 'Reception', model: 'M4317-PLVE', address: '192.168.1.25', user: 'mvms', local: false,
    reachable: false, problem: 'offline', error: 'No answer from the camera. Check that it is powered and on the network', firmware: '11.11.124', disks: [], conditions: CONDITIONS, streamProfiles: [],
    channels: [{ id: 'B8A44F100005/1', name: 'Reception', rotation: 0 }],
    rules: [rule({ name: 'Motion', channel: 'B8A44F100005/1' })],
  },
  {
    id: 'B8A44F100006', name: 'Back office', model: 'M3085-V', address: '192.168.1.26', user: 'mvms', local: false,
    reachable: false, problem: 'auth', error: 'The camera refused the stored user or password. Enter the current ones and save', firmware: '12.6.85', disks: [], conditions: CONDITIONS, streamProfiles: [],
    channels: [{ id: 'B8A44F100006/1', name: 'Back office', rotation: 0 }],
    rules: [],
  },
  {
    id: 'B8A44F100007', name: 'Yard', model: 'P1468-LE', address: '192.168.1.27', user: 'mvms', local: false,
    reachable: true, firmware: '12.6.85', disks: [{ id: 'SD_DISK', name: 'SD card 1', totalBytes: 512000000000, freeBytes: 0, retentionDays: 0, status: 'unformatted' }], conditions: CONDITIONS, streamProfiles: [],
    channels: [{ id: 'B8A44F100007/1', name: 'Yard', rotation: 0 }],
    rules: [],
  },
]

let appSettings: AppSettings = { verifyHttps: false }

let views: View[] = [
  {
    id: 'v1', name: 'Entrances',
    tiles: [
      { channel: 'B8A44F100001/1', x: 0, y: 0, w: 12, h: 20 },
      { channel: 'B8A44F100005/1', x: 12, y: 0, w: 8, h: 10 },
      { channel: 'B8A44F100004/1', x: 12, y: 10, w: 8, h: 10 },
    ],
  },
  {
    id: 'v2', name: 'Warehouse',
    tiles: [
      { channel: 'B8A44F100003/1', x: 0, y: 0, w: 10, h: 10 },
      { channel: 'B8A44F100003/2', x: 10, y: 0, w: 10, h: 10 },
      { channel: 'B8A44F100003/3', x: 0, y: 10, w: 7, h: 10 },
      { channel: 'B8A44F100003/4', x: 7, y: 10, w: 7, h: 10 },
      { channel: 'B8A44F100002/1', x: 14, y: 10, w: 6, h: 10 },
    ],
  },
]

// Deterministic pseudo-random numbers so a channel's fake recordings stay the same between calls.
// What a network search finds: a hundred cameras on two subnets.
const MODELS = ['Q1656-LE', 'P1468-LE', 'M3085-V', 'P3265-LVE', 'M4317-PLVE', 'Q3538-LVE', 'P1465-LE', 'M2036-LE', 'P3738-PLE', 'Q6135-LE']
const POOL: Found[] = Array.from({ length: 100 }, (_, i) => ({
  model: 'AXIS ' + MODELS[i % MODELS.length],
  address: i < 60 ? `192.168.1.${31 + i}` : `192.168.2.${11 + i - 60}`,
  serial: 'B8A44F3C' + (0x21d0 + i).toString(16).toUpperCase(),
}))

function rng(seed: string) {
  let h = 2166136261
  for (const c of seed) h = Math.imul(h ^ c.charCodeAt(0), 16777619)
  return () => {
    h += 0x6d2b79f5
    let t = h
    t = Math.imul(t ^ (t >>> 15), t | 1)
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61)
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

const started = Date.now()

function makeRecordings(dev: Device, ch: Device['channels'][number]): Segment[] {
  const end = dev.reachable ? started : started - 3 * HOUR
  const rules = dev.rules.filter((r) => r.enabled && r.channel === ch.id)
  const out: Segment[] = []
  if (!rules.length) return out
  const r = rng(ch.id)
  if (rules.some((x) => x.action === 'record-while-active' && x.condition.startsWith('Schedule'))) {
    // Continuous with one short gap per day.
    let t = end - 14 * DAY
    while (t < end) {
      out.push({ start: t, end: Math.min(end, t + DAY - Math.floor(r() * 40 + 5) * MIN), kind: 'continuous' })
      t += DAY
    }
    return out
  }
  let t = end - 30 * DAY
  while (t < end) {
    t += Math.floor(r() * 160 + 15) * MIN
    const len = Math.floor(r() * 6 * MIN + 20_000)
    if (t + len < end) out.push({ start: t, end: t + len, kind: 'event' })
    t += len
  }
  return out
}

const slug = (s: string) => s.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')
const hhmm = (t: number) => {
  const d = new Date(t)
  return String(d.getHours()).padStart(2, '0') + String(d.getMinutes()).padStart(2, '0')
}

export const fakeApi: Api = {
  async listDevices() {
    await wait(120)
    return clone(devices)
  },
  async role() {
    return new URLSearchParams(location.search).get('role') === 'operator' ? 'operator' : 'admin'
  },
  async getSettings() {
    return clone(appSettings)
  },
  async saveSettings(next) {
    await wait(200)
    appSettings = clone(next)
  },
  async listViews() {
    await wait(60)
    return clone(views)
  },
  async recordings(channelId) {
    await wait(80)
    for (const d of devices) for (const c of d.channels) if (c.id === channelId) return makeRecordings(d, c)
    return []
  },
  async discover(): Promise<Found[]> {
    await wait(900)
    return POOL.filter((f) => !devices.some((d) => d.address === f.address))
  },
  async verify(address): Promise<VerifyResult> {
    await wait(300 + Math.random() * 600)
    address = address.trim()
    if (!address) throw new Error('No address')
    // One camera in the fake network has another password, to show what a failed check looks like.
    if (address === '192.168.1.36') throw new Error('Wrong user or password')
    const known = POOL.find((f) => f.address === address)
    return {
      model: known?.model ?? 'AXIS P3265-LVE',
      serial: known?.serial ?? 'B8A44F' + Math.floor(Math.random() * 0xffffff).toString(16).toUpperCase().padStart(6, '0'),
      firmware: '12.6.85',
      channels: 1,
      storage: 'SD card, 256 GB',
      clockOffsetSeconds: address.endsWith('.31') ? -4 : 0,
    }
  },
  async addDevice(address, user, _password, info) {
    await wait(80)
    const name = info.model.replace(/^AXIS /, '')
    devices.push({
      id: info.serial, name, model: name, address, user, local: false, reachable: true, firmware: info.firmware,
      disks: [{ id: 'SD_DISK', name: 'SD card 1', totalBytes: 256000000000, freeBytes: 256000000000, retentionDays: 0, status: 'ok' }], conditions: CONDITIONS, streamProfiles: [], rules: [],
      channels: [{ id: info.serial + '/1', name, rotation: 0 }],
    })
  },
  async updateDevice(id, patch) {
    await wait(600)
    const d = devices.find((x) => x.id === id)
    if (!d) throw new Error('Unknown device')
    d.name = patch.name
    if (d.channels.length === 1) d.channels[0].name = patch.name
    if (!d.local) {
      d.address = patch.address
      d.user = patch.user
    }
  },
  async removeDevice(id) {
    await wait(300)
    const i = devices.findIndex((x) => x.id === id)
    if (i < 0) return
    const gone = devices[i].channels.map((c) => c.id)
    devices.splice(i, 1)
    for (const v of views) v.tiles = v.tiles.filter((t) => !gone.includes(t.channel))
  },
  async setRetention(deviceId, diskId, days) {
    await wait(200)
    const disk = devices.find((x) => x.id === deviceId)?.disks.find((x) => x.id === diskId)
    if (disk) disk.retentionDays = days
  },
  async saveRule(deviceId, r) {
    await wait(500)
    const d = devices.find((x) => x.id === deviceId)
    if (!d) throw new Error('Unknown device')
    const i = d.rules.findIndex((x) => x.id === r.id)
    if (i >= 0) d.rules[i] = clone(r)
    else d.rules.push({ ...clone(r), id: 'r' + nextRule++ })
  },
  async deleteRule(deviceId, ruleId) {
    await wait(300)
    const d = devices.find((x) => x.id === deviceId)
    if (d) d.rules = d.rules.filter((x) => x.id !== ruleId)
  },
  async createStreamProfile(deviceId, p) {
    await wait(400)
    const d = devices.find((x) => x.id === deviceId)
    if (!d) throw new Error('Unknown device')
    d.streamProfiles = [...d.streamProfiles.filter((x) => x.name !== p.name), clone(p)]
  },
  async saveView(view) {
    await wait(60)
    const i = views.findIndex((v) => v.id === view.id)
    if (i >= 0) views[i] = clone(view)
    else views.push(clone(view))
  },
  async deleteView(id) {
    await wait(60)
    views = views.filter((v) => v.id !== id)
  },
  async exportRange(channelIds, from, to) {
    await wait(600)
    const files: string[] = []
    for (const d of devices) {
      for (const c of d.channels) {
        if (!channelIds.includes(c.id)) continue
        for (const s of makeRecordings(d, c)) {
          if (s.end <= from || s.start >= to) continue
          files.push(`${slug(c.name)}_${hhmm(Math.max(s.start, from))}_${hhmm(Math.min(s.end, to))}.mkv`)
        }
      }
    }
    return files
  },
}
