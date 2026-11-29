export interface Segment {
  start: number
  end: number
  kind: 'continuous' | 'event'
  /** The camera's recording and the disk it is on; playback and export need them. */
  recordingId?: string
  diskId?: string
}

export interface Channel {
  id: string
  name: string
  /** Image rotation set on the camera. 90 and 270 give a portrait (corridor format) picture. */
  rotation: 0 | 90 | 180 | 270
}

/** The two rule actions on the camera that record video. */
export type RecordAction = 'record' | 'record-while-active'

/** A rule on the camera whose action records video. Read from the camera, not stored by the app. */
export interface Rule {
  id: string
  name: string
  enabled: boolean
  /** The condition that triggers the rule, as the camera names it. */
  condition: string
  action: RecordAction
  storage: string
  /** Channel (view area) that is recorded. */
  channel: string
  /** Name of a stream profile on the camera; empty = the camera's default stream. */
  streamProfile: string
  prebuffer: number
  /** Only used by 'record'; 'record-while-active' stops when the condition ends. */
  postbuffer: number
}

export interface StreamProfile {
  name: string
  codec: 'H.264' | 'H.265'
  resolution: string
  fps: number
}

/** A storage target on the camera: the SD card or a bound network share. Both have the same settings. */
export interface Disk {
  /** The camera's disk id, e.g. SD_DISK or NetworkShare. */
  id: string
  name: string
  totalBytes: number
  freeBytes: number
  /** Recordings older than this are removed. 0 = keep as long as there is space. */
  retentionDays: number
  /**
   * Whether the camera can record to it. A full disk still records (the camera removes the oldest recordings).
   * missing = no card inserted or share not connected, unmounted = present but not mounted,
   * unformatted = needs formatting, locked = write-protected or encrypted without its key, failed = broken.
   */
  status: 'ok' | 'full' | 'missing' | 'unmounted' | 'unformatted' | 'locked' | 'failed'
}

export interface Device {
  id: string
  name: string
  model: string
  address: string
  /** Account the backend uses on this camera. The password is never sent to the browser. */
  user: string
  local: boolean
  reachable: boolean
  /** What kind of problem keeps the camera from being used. Set when reachable is false. */
  problem?: 'offline' | 'auth' | 'certificate' | 'firmware'
  /** The same problem as one plain sentence that says what to do. */
  error?: string
  firmware: string
  disks: Disk[]
  /** Conditions the camera offers for rules. */
  conditions: string[]
  streamProfiles: StreamProfile[]
  rules: Rule[]
  channels: Channel[]
}

/** One camera placed on a view's 20 x 20 grid. x and y are the top-left cell, w and h the size in cells. */
export interface Placed {
  channel: string
  x: number
  y: number
  w: number
  h: number
}

export interface View {
  id: string
  name: string
  tiles: Placed[]
}

export interface Found {
  model: string
  address: string
  serial: string
}

export interface VerifyResult {
  model: string
  serial: string
  firmware: string
  channels: number
  storage: string
  clockOffsetSeconds: number
}

export interface AppSettings {
  /**
   * Check each camera's HTTPS certificate against the host's trusted certificates. Off by default, because
   * cameras usually carry a self-signed certificate; the connection is encrypted either way.
   */
  verifyHttps: boolean
}

/** Everything the UI needs from the backend. The fake and the real client both implement this. */
export interface Api {
  /** What the logged-in account may do. Operators watch; admins also configure. */
  role(): Promise<'admin' | 'operator'>
  listDevices(): Promise<Device[]>
  listViews(): Promise<View[]>
  /** Settings that apply to the whole app, for every user. */
  getSettings(): Promise<AppSettings>
  saveSettings(settings: AppSettings): Promise<void>
  recordings(channelId: string): Promise<Segment[]>
  discover(): Promise<Found[]>
  verify(address: string, user: string, password: string): Promise<VerifyResult>
  addDevice(address: string, user: string, password: string, info: VerifyResult): Promise<void>
  /** Changes how the backend reaches a camera. An empty password keeps the stored one. */
  updateDevice(id: string, patch: { name: string; address: string; user: string; password: string }): Promise<void>
  removeDevice(id: string): Promise<void>
  /** Sets how long a disk keeps recordings. 0 days = as long as there is space. */
  setRetention(deviceId: string, diskId: string, days: number): Promise<void>
  /** Creates the rule when its id is empty, otherwise replaces it. */
  saveRule(deviceId: string, rule: Rule): Promise<void>
  deleteRule(deviceId: string, ruleId: string): Promise<void>
  createStreamProfile(deviceId: string, profile: StreamProfile): Promise<void>
  saveView(view: View): Promise<void>
  deleteView(id: string): Promise<void>
  exportRange(channelIds: string[], from: number, to: number): Promise<string[]>
}
