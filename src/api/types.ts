export interface Segment {
  start: number
  end: number
  kind: 'continuous' | 'event'
  /** The camera's recording and the disk it is on; playback and export need them. */
  recordingId?: string
  diskId?: string
  /** Still being written: it lasts until now, not until `end` (the time of the answer). */
  open?: boolean
}

/** One enabled view area of a camera: a sensor, an extra view area, or a quad / group view. */
export interface Channel {
  id: string
  name: string
  /** Image rotation set on the camera. 90 and 270 give a portrait (corridor format) picture. */
  rotation: 0 | 90 | 180 | 270
  /** VAPIX camera number (RTSP camera=, rules' camera=). */
  index?: number
  /** The camera's own name for the view area, e.g. "Camera 2" or "Quad view". */
  cameraName?: string
  /** Image sensor, 0-based. */
  source?: number
  /** Width / height of the upright picture. */
  aspect?: number
  /** The admin's own name, which replaces the generated one. */
  label?: string
  /** Resolutions the camera can stream for it ("1920x1080"), largest first. */
  sizes?: string[]
}

/** The two rule actions on the camera that record video. */
/** An event a rule can react to, as the camera declares it. */
export interface Condition {
  /** The event topic, e.g. tnsaxis:CameraApplicationPlatform/VMD/Camera1ProfileANY. */
  id: string
  label: string
  /** The topic's first part, e.g. Device or Video source. */
  group: string
  /** True for events with an on/off state; only those can hold "record while active". */
  stateful: boolean
}

export type RecordAction = 'record' | 'record-while-active'

/** A rule on the camera whose action records video. Read from the camera, not stored by the app. */
export interface Rule {
  id: string
  name: string
  enabled: boolean
  /** The event topic that triggers the rule: the id of one of the device's conditions. */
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
  /** Conditions (events) the camera offers for rules. */
  conditions: Condition[]
  streamProfiles: StreamProfile[]
  /** The camera can send sound. */
  audio: boolean
  rules: Rule[]
  channels: Channel[]
  /** Channel numbers (1-based, the n of "<device>/<n>") the operator can pan, tilt and zoom. */
  ptz: number[]
}

/** What one PTZ channel offers, as the camera lists it. */
export interface PtzInfo {
  /** Continuous pan and tilt. */
  move: boolean
  /** Relative zoom. */
  zoom: boolean
  /** Go to the home position. */
  home: boolean
  /** Preset names, in the camera's order. */
  presets: string[]
}

/**
 * One PTZ command. A move runs until its stop (or the camera's safety timeout); pan and tilt are speeds
 * -100..100, right and up positive. zoom is relative steps, -9999..9999, in positive.
 */
export type PtzCommand =
  | { channel: number; action: 'move'; pan: number; tilt: number }
  | { channel: number; action: 'stop' }
  | { channel: number; action: 'zoom'; zoom: number }
  | { channel: number; action: 'home' }
  | { channel: number; action: 'preset'; preset: string }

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

/** A camera that answered the network search and is not added yet. */
export interface Found {
  /** e.g. AXIS P3265-LVE */
  model: string
  /** IPv4 address the camera answered from; this is what gets verified and stored. */
  address: string
  serial: string
  /** The friendly name the camera announces (Bonjour name without " - <serial>"), when it is not just the model. */
  name?: string
  /** Its hostname, e.g. axis-b8a44f3c21d0.local, when it announced one. */
  hostname?: string
  /** MAC address, upper case with colons. */
  mac?: string
  /** AXIS OS version, when the camera tells it without a login. */
  firmware?: string
  /** Which searches it answered. */
  via?: ('ws-discovery' | 'mdns')[]
  /** Already registered under this name. The dialog counts these and does not list them. */
  added?: string
}

export interface VerifyResult {
  model: string
  serial: string
  firmware: string
  channels: number
  storage: string
  clockOffsetSeconds: number
}

/** One camera's clock against the host's, checked every 10 seconds while the UI is open. */
export interface ClockState {
  /** Camera minus host; positive means the camera is ahead. */
  offsetSeconds: number
  /** When it was measured, ms since 1970. */
  checkedAt: number
  /** Set when the camera did not tell its time. */
  error?: string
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
  /** Clock offsets by device id. Polling this also keeps the backend checking. */
  clocks(): Promise<Record<string, ClockState>>
  /** The events a camera offers right now, read from the camera (for the trigger dialog). */
  conditions(deviceId: string): Promise<Condition[]>
  discover(): Promise<Found[]>
  verify(address: string, user: string, password: string): Promise<VerifyResult>
  addDevice(address: string, user: string, password: string, info: VerifyResult): Promise<void>
  /** Changes how the backend reaches a camera. An empty password keeps the stored one. */
  updateDevice(id: string, patch: { name: string; address: string; user: string; password: string; labels?: Record<string, string> }): Promise<void>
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
  /** What a PTZ channel offers and its presets. */
  ptzInfo(deviceId: string, channel: number): Promise<PtzInfo>
  /** Sends one PTZ command to a channel listed in the device's ptz. */
  ptz(deviceId: string, command: PtzCommand): Promise<void>
}
