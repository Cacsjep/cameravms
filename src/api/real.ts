import type { Api, AppSettings, ClockState, Condition, Device, Found, PtzInfo, Rule, Segment, StreamProfile, VerifyResult, View } from './types'

// The real client. The page lives at /local/cameravms/ui/ on the camera, and every API path sits one level
// up (../api/op, ../ws/op, ../api/admin): each is its own reverse-proxy path with its own minimum role, and
// the backend refuses a route reached through another one. Under the Vite dev server ../api is /api.
// The camera's own login protects all of it.
const root = '../'

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch(root + path, {
      method,
      cache: 'no-store',
      credentials: 'same-origin',
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new Error('No answer from the host camera. Check the connection and try again')
  }
  if (!res.ok) {
    let message = res.status === 403 ? 'Your account may not do this' : `The host camera answered ${res.status}`
    try {
      message = (await res.json()).error || message
    } catch {
      // not JSON: keep the generic sentence
    }
    throw new Error(message)
  }
  return res.json() as Promise<T>
}

let admin = false
const enc = encodeURIComponent

export const realApi: Api = {
  // Admin paths are only let through for admin accounts, so one harmless call tells the role.
  async role() {
    admin = await fetch(root + 'api/admin/ping', { cache: 'no-store', credentials: 'same-origin' }).then((r) => r.ok, () => false)
    return admin ? 'admin' : 'operator'
  },
  listDevices: () => call<Device[]>('GET', admin ? 'api/admin/devices' : 'api/op/devices'),
  listViews: () => call<View[]>('GET', 'api/op/views'),
  getSettings: () => call<AppSettings>('GET', 'api/op/settings'),
  async saveSettings(settings) {
    await call('PUT', 'api/admin/settings', settings)
  },
  recordings: (channelId) => call<Segment[]>('GET', 'api/op/recordings?channel=' + enc(channelId)),
  clocks: () => call<Record<string, ClockState>>('GET', 'api/op/clocks'),
  conditions: (deviceId) => call<Condition[]>('GET', `api/admin/devices/${enc(deviceId)}/conditions`),
  discover: () => call<Found[]>('POST', 'api/admin/discovery', {}),
  verify: (address, user, password) => call<VerifyResult>('POST', 'api/admin/devices/verify', { address, user, password }),
  async addDevice(address, user, password) {
    await call('POST', 'api/admin/devices', { address, user, password })
  },
  async updateDevice(id, patch) {
    await call('PUT', 'api/admin/devices/' + enc(id), patch)
  },
  async removeDevice(id) {
    await call('DELETE', 'api/admin/devices/' + enc(id))
  },
  async setRetention(deviceId, diskId, days) {
    await call('PUT', `api/admin/devices/${enc(deviceId)}/disks/${enc(diskId)}/retention`, { days })
  },
  async saveRule(deviceId, rule: Rule) {
    await call('POST', `api/admin/devices/${enc(deviceId)}/rules`, rule)
  },
  async deleteRule(deviceId, ruleId) {
    await call('DELETE', `api/admin/devices/${enc(deviceId)}/rules/${enc(ruleId)}`)
  },
  async createStreamProfile(deviceId, profile: StreamProfile) {
    await call('POST', `api/admin/devices/${enc(deviceId)}/streamprofiles`, profile)
  },
  async saveView(view) {
    await call('PUT', 'api/admin/views/' + enc(view.id), view)
  },
  async deleteView(id) {
    await call('DELETE', 'api/admin/views/' + enc(id))
  },
  // One file per recording in the range. The browser downloads each straight from the camera through the host.
  async exportRange(channelIds, from, to) {
    const query = channelIds.map((c) => 'channel=' + enc(c)).join('&') + `&from=${Math.round(from)}&to=${Math.round(to)}`
    const files = await call<{ name: string; url: string }[]>('GET', 'api/op/export/list?' + query)
    files.forEach((f, i) => {
      // A short gap between downloads: browsers drop several started in the same instant.
      setTimeout(() => {
        const a = document.createElement('a')
        a.href = root + f.url
        a.download = f.name
        a.style.display = 'none'
        document.body.append(a)
        a.click()
        a.remove()
      }, i * 700)
    })
    return files.map((f) => f.name)
  },
  ptzInfo: (deviceId, channel) => call<PtzInfo>('GET', `api/op/devices/${enc(deviceId)}/ptz/presets?channel=${channel}`),
  async ptz(deviceId, command) {
    await call('POST', `api/op/devices/${enc(deviceId)}/ptz`, command)
  },
}

/** The WebSocket that carries a camera's video, relayed by the host. */
export const streamUrl = (deviceId: string) => {
  const u = new URL(root + 'ws/op/stream/' + enc(deviceId), location.href)
  u.protocol = u.protocol === 'https:' ? 'wss:' : 'ws:'
  u.hash = ''
  return u.toString()
}
