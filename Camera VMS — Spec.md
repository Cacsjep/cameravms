# Camera VMS — Spec

Nov 29, 2026 · @chris

## Goal and scope

One ACAP on one "host" camera gives a browser a small VMS for several Axis devices: add cameras, watch live, play back edge recordings on a shared timeline, export clips, and set up when each camera records. No server, no native client, no Axis account.

In scope for v1:

- Add devices by network search or manually (address, port, credentials)
- Live view in tile grids across devices, H.264
- Playback of edge recordings (SD card or NAS) with one timeline track per channel
- Export of a time range per channel
- Recording rules read from each camera and created, edited or deleted from the app; retention set per storage
- Access by the host camera's own accounts (operator, admin); the host runs AXIS OS 12 or later

Out of scope for v1: storing video on the host, transcoding, H.265/AV1 playback, non-Axis cameras, remote access through a cloud relay, user management of its own, PTZ and audio (cheap to add later, both exist in the reference).

Target size: up to 16 devices registered, up to 6 streams on screen at once. Simplicity is the rule for every screen: a setting the camera already handles well by default is not exposed.

## Reference: microvms-acap

[microvms-acap](https://github.com/reschcloud/microvms-acap) is a frontend-only ACAP: the page calls the camera's VAPIX on the same origin with the camera's login, and the packaged process only keeps the app in "Running". That design is why it cannot reach a second camera.

| Area | microvms-acap today | This spec |
| --- | --- | --- |
| Devices | Channels of one camera | Many cameras, each with its channels |
| Backend | None (placeholder process) | Go service on the host camera |
| Video path | Browser to `/rtsp-over-websocket`, MSE via media-stream-library-js | Same player, WebSocket relayed by the backend for remote devices |
| Timeline | `record/list.cgi` | Same call per device, merged in the UI |
| Export | `exportrecording.cgi`, MKV, joined in the browser | Same, streamed through the backend |
| Recording setup | Read-only, configured in AXIS OS | Profiles written as owned rules |
| License | AGPL-3.0-only | AGPL-3.0, own frontend code; the reference is the visual model only |

What carries over unchanged as a concept: RTSP over WebSocket with MSE, low-resolution profiles for grids, MKV as export format, approximate clip edges on the timeline.

## UI structure

The app has one viewing page and one configuration mode; there is no top bar and no menu.

- **Viewing page.** Video tiles fill the screen. A two-way switch at the bottom centre selects Live or Archive. By default all cameras are shown in automatic pages, changed by swipe or the arrow keys, with no on-screen page buttons. An admin can also save named views (which camera sits in which tile); the viewing page then steps through pages and views alike.
- **Archive.** The same tiles play recordings, and a timeline panel with play controls appears above the switch. Export is not a separate screen: the user marks a range on the timeline and an Export button appears next to it. Tapping tiles selects them for export; with none selected, every tile with footage in the range is exported. Timeline bars carry no names: they follow the tile order, and pointing at a tile highlights its bar and the reverse.
- **Configuration.** One button at the top right enters configuration: devices with their recording rules, views and appearance. "Done" returns to the viewing page. Configuration has three parts: Devices, Views and General. The button is visible to everyone; operators get a read-only device list without addresses, and only admins can change anything.
- **HTTPS only.** The UI is used over HTTPS on the host, and the backend talks to every camera over HTTPS and WSS. There is no HTTP option, so the add-device form has no protocol or port field; a non-standard port is typed as `address:port`.

**Cut-out controls.** Every screen is one surface with its controls set into notches cut from the surface's edge, with inverted (concave) rounded corners where the surface flows around them, as on a browser's active tab. The positions are fixed: top left goes back or closes, top right is the screen's secondary action (configure, add), and bottom centre holds the main control (the Live / Archive switch, the Devices / Views switch, or the primary button such as Save, Review and Apply). Controls sit on the page background, with no blur or shadow.

**Lists.** Devices and Views are full-width rows, not cards, and pages carry no title. Devices is a table in the app's own style: one strip per camera with name, address, model, AXIS OS, storage (size, a usage bar, percent used, how long it keeps recordings) and the number of active recording rules. Each strip has two pockets cut into its ends: an icon on the left that says what the row is, and the open arrow on the right. When there is less room (small window, or the side panel is open) the table drops AXIS OS, then model, then address and the usage bar. An unreachable camera shows an orange warning and one sentence instead of its storage. Operators do not see the address column.

**Side panel.** On the Devices page nothing opens as a separate page. Adding a device, editing a device (name, address, user, password, remove), editing a recording rule and creating a stream profile all slide in from the right as a second panel beside the list, which stays visible and gets narrower. The top-right button becomes Close while the panel is open, and the panel carries its own Save button in a bottom cut-out. On a narrow screen the panel covers the list.

**Forms.** Forms use the same shapes as the rest of the app, not a platform's settings list. Every field is its own strip. A value that can be changed sits in a pocket cut into the strip's right end; a read-only value is plain text on the strip. On/off and two-way choices are two-part pills like the Live / Archive switch. Actions are round buttons: add in a pocket or beside a heading, delete in the panel's top-left notch (press twice to confirm), Save in the bottom notch. The Devices list is a table of such strips with the columns name, address, model, AXIS OS, storage and number of recording rules; a camera's rules are listed in its side panel.

**Appearance.** Configuration has a third part, Appearance, open to operators too and stored per browser: dark or light theme, and whether video keeps its aspect ratio or fills the pane.

**General.** The Appearance part is now called General. Besides the two per-browser settings it holds one setting for the whole app, changed by admins only and stored by the backend: **Verify HTTPS**, off by default. Off, the backend accepts any camera certificate (cameras usually carry a self-signed one); the connection is still encrypted. On, the backend only connects to cameras whose certificate is trusted by the host, and a camera that fails the check is shown as "Certificate changed" or unreachable with the reason.

**Open camera interface.** The device panel has a link that opens the camera's own web interface (https://address) in a new tab, for everything this app does not do: formatting an SD card, binding a network share, firmware.

**Rotated cameras.** A camera rotated by 90 or 270 degrees delivers a portrait (corridor format) picture. The backend reports each channel's rotation; tiles, previews and the "keep aspect ratio" setting use the picture's real shape (9:16 instead of 16:9), and a preview always shows the whole upright picture uncropped.

**View builder.** A saved view is built on a 20 x 20 grid that stands for the screen. Cameras are dragged from a list onto the grid, then moved, resized and removed there; tiles snap to cells and cannot overlap. The view stores each camera's cell position and size, and the viewing page lays the tiles out on the same grid.

**Timeline and export, as built in the prototype.** The playhead stays in the centre of the timeline and the recordings move under it: dragging left or right scrubs through time, the wheel zooms. Each track carries its camera name on the left. Export is a mode: pressing Export shows a range on the timeline whose ends can be dragged, tiles can be tapped to limit the export to them, and a second Export starts it; Cancel leaves the mode. This replaces the earlier "drag to mark" and "no names" decisions above.

**Enlarge.** A double-click on a tile shows that camera alone; a second double-click or Esc returns to the grid. It works in Live and in Archive. In Archive the timeline then has one track, and playback, previous/next clip and export apply to that camera only.

**Accent colour.** There is one accent, Axis yellow (#ffcc33) with black text: the primary button (Save, Verify, Add, Export), focus rings and the export selection. Recordings on the timeline and storage usage bars are blue. Delete is red.

**Icons.** All icons are Material Design Icons, bundled with the frontend from the @mdi/js package (Apache 2.0). Nothing is loaded from the network at run time.

## Stack decision

Use a Go backend with plain `net/http`, exposed through the manifest's `reverseProxy`. Multi-device needs a backend, and live video needs WebSockets, which rules out FastCGI as the main transport.

| Option | Verdict | Why |
| --- | --- | --- |
| Frontend only, browser calls each camera | Rejected | Cross-origin calls, a login per camera, self-signed certificates and WebSocket auth all break in the browser |
| Go + FastCGI | Rejected for video | Fine for JSON, but no WebSocket upgrade. Video would need server-side remux to chunked fMP4: more code and more CPU on the host |
| Go + reverse proxy (http + ws) | **Chosen** | Apache on the camera does TLS and login with the camera's accounts, per path and role. The Go server listens on localhost only and needs no auth code |
| Go server on its own port | Rejected | Own TLS, own user database, extra open port |

The reverse proxy is not overkill here: it is a few manifest lines and it removes work (auth, TLS, roles) instead of adding it. The ACAP docs describe `reverseProxy` targets as [FastCGI or URI (http or web socket)](https://www.developer.axis.com/acap/develop/manifest-schemas/schema-field-descriptions-v1.6.0) with access `admin`, `operator`, `viewer` or `anonymous`, and the [web server guide](https://developer.axis.com/acap/develop/web-server-via-reverse-proxy/) shows the manifest form.

```json
"configuration": {
  "settingPage": "index.html",
  "reverseProxy": [
    { "apiPath": "ui",        "target": "http://localhost:2718", "access": "operator" },
    { "apiPath": "api/op",    "target": "http://localhost:2718", "access": "operator" },
    { "apiPath": "ws/op",     "target": "ws://localhost:2718",   "access": "operator" },
    { "apiPath": "api/admin", "target": "http://localhost:2718", "access": "admin" }
  ]
}
```

The role is encoded in the path because the backend should not depend on Apache forwarding the user or group. Exact field names (`apiType` in older schemas) and whether the proxy strips the prefix must be checked against the schema version used for the build.

| Layer | Choice | Note |
| --- | --- | --- |
| Backend | Go, stdlib `net/http`, one WebSocket library, small digest-auth client | No vdo, larod or axevent needed, so the binary can stay pure Go (no cgo) |
| goxis | Build, packaging, manifest generation, syslog | Its `axmanifest` package already models `reverseProxy`; native bindings are not required by this app |
| Frontend | TypeScript, Vite, a small component framework, media-stream-library-js (MIT) | Built to static files, embedded in the Go binary (`embed.FS`), served under `ui` so operators can open it |
| Storage | One JSON file in the app's `localdata`, written atomically | 16 devices do not need a database |
| Targets | aarch64 and armv7hf | Host needs AXIS OS 12 or later; it only relays bytes |

## Development workflow

The UI is developed on the dev machine with Vite's dev server and hot reload; no ACAP build or upload is needed for a UI change.

| Mode | Backend runs | Vite proxies to | Use for |
| --- | --- | --- | --- |
| Local | On the dev machine (`go run`, dev flag) | `http://localhost:2718` | Daily UI and API work |
| On camera | Installed ACAP on a host camera | `https://<camera>/local/<appName>/` | Checking login, roles and the reverse proxy |

- The frontend calls the API with relative paths only (`api/op/...`, `ws/op/...`), and Vite builds with `base: './'`. The same bundle then works under Vite, under `/local/<appName>/ui/` on the camera, and behind any prefix.
- `vite.config.ts` proxies `api` and `ws` to the chosen target with `ws: true`; in camera mode also `changeOrigin: true` and `secure: false` for the self-signed certificate. The target comes from an environment variable, so switching modes is one setting.
- Local mode works because the backend is pure Go: it runs unchanged on Windows, macOS or Linux and talks to real cameras over the network. With the dev flag it skips the "request came through Apache" check, accepts the Vite origin, keeps its JSON store in the working directory, and treats the host camera as an ordinary remote device, since the ACAP service account only exists on a camera.
- The dev flag is a build tag, so a release binary cannot be started in dev mode.
- In camera mode the browser logs in to the camera through the proxy. Whether the WebSocket handshake reuses that login from the Vite origin is part of the spike; local mode does not depend on it.
- A backend change in local mode is a restart of `go run`. Only a change that touches the manifest or packaging needs a new `.eap` on a camera.

**No UI caching.** The backend serves every file under `ui` with `Cache-Control: no-store` and no `ETag` or `Last-Modified`, so the browser always loads the UI that belongs to the installed version. The bundle is small and served from the camera on the local network, so the cost is negligible. API responses carry the same header. Vite's dev server already serves uncached.

## Architecture

The browser has one origin and one login: the host camera. Apache on the host authenticates each request and hands it to the Go backend, which is the only component that talks to cameras. It reaches the host's own VAPIX with the ACAP's service account and the other cameras with their stored accounts.

&#91;embedded content: architecture · browser, host camera, remote cameras\]

- Video never touches the host's storage and is never decoded there; the backend copies bytes between two WebSockets.
- Recordings stay on each camera. If the host is offline, every camera keeps recording by its own rules; only the shared view is gone.
- The backend holds no session state beyond open relays, so restarting the ACAP only interrupts playing tiles.

## Devices

Devices are added from a search result, by typing an address, or both; every camera passes the same verify step before it is saved. Several cameras can be added in one go.

1. **Search.** The backend sends a WS-Discovery probe and an mDNS query from the host camera and lists answers that are not yet registered. Search only reaches the host's own subnet.
2. **Manual.** Address or hostname, user, password. The connection is always HTTPS.
3. **Verify.** The backend reads model, serial, firmware and channel count (`basicdeviceinfo.cgi`, `param.cgi`), checks storage (`disks/list.cgi`) and compares the clock (`time.cgi`). The serial number is the device identity, so an address change does not create a duplicate.
4. **Save.** Name, address, credentials, channels and the TLS fingerprint seen at verify time.

**Several at once.** The search result can hold a hundred cameras or more, so it has a search field (model, address or serial), scrolls in its own box, and has Select All for what is currently shown. The admin picks any number of cameras, optionally types one more address, and enters one user and password that all of them share. Verify checks every picked camera, six at a time, and writes the result on its row: the AXIS OS version when it answered, or an orange warning with the reason. The button then reads Add with the number of cameras that passed. Cameras that failed stay in the panel so the account can be corrected for them; changing the user or password discards all earlier checks.

Rules:

- The host camera is always present as device `local`. The backend reaches it with the ACAP's VAPIX service account, so it uses the same code path as every other camera and no credential is entered for it.
- Remote devices are stored with an admin account, so live, playback, export and rule writing work without asking again. A dedicated admin account per camera, used only by this app, keeps access revocable.
- Every remote connection is HTTPS and pins the certificate fingerprint on first use; a changed fingerprint blocks the device until an admin confirms.
- Clock offset above 2 s against the host is shown on the device, because a shared timeline is only correct with NTP on all cameras.
- Device state (reachable, storage present, recording) is polled every 30 s only while a UI session is open.

## Live view

The browser plays every tile with media-stream-library-js over a WebSocket; that WebSocket ends at the backend, which pipes it byte for byte to each camera's own `/rtsp-over-websocket`.

- The backend opens the upstream WebSocket with HTTP digest auth and then copies frames in both directions without touching the media. No remux, no transcode, so host CPU stays low.
- Layouts: 1, 2, 4, 6 tiles and automatic. A tile is bound to device + channel. Automatic pages need no setup; saved views are shared by all users and stored on the host.
- Grids use a low-resolution profile, a single tile uses the full one. Each device has two stream settings: `grid` and `full`.
- The backend caps concurrent relays (default 8) and closes upstream connections when the browser side closes, including on tab close.
- A tile shows the device name and a single error line when the stream fails (unreachable, auth, codec not H.264). There is no RTSP fallback on port 554: a camera that refuses the WebSocket path is unsupported.

## Recordings, timeline and export

Recordings stay on each camera's own storage; the app only indexes, plays and exports them.

**Timeline**

- One track per visible channel, fed by `record/list.cgi` of that device, requested for the visible time window only and cached in the backend for 60 s.
- Continuous and event recordings are drawn in two colours. Clip edges are approximate (keyframes, Zipstream), as in the reference.
- One playhead for all tracks. Zoom from 1 hour to 30 days. A channel without footage at the playhead shows an empty tile, not an error.

**Playback**

- Same relay as live, with `recordingid` and a `Range: npt=` start. Each tile plays its own recording; tiles are started from the same wall-clock time.
- Controls: play, pause, skip 5 s and 30 s, previous and next clip, speed 1x in v1.
- Sync between tiles is best effort (about one second). Frame-accurate sync is out of scope.

**Export**

- The user marks a range on the Archive timeline and may select tiles; with none selected, every tile with footage in that range is exported. The backend calls `record/export/exportrecording.cgi` on each device and streams the MKV to the browser without buffering it on the host.
- One file per channel, named `device_channel_start_end.mkv`. A range that spans several recordings gives one file per recording. Nothing is joined, so neither the host nor the browser holds a clip in memory.
- Export requires the operator role and is written to the audit log (who, device, range).

## Recording rules

The app does not keep recording profiles of its own. It reads the rules that exist on each camera, shows the ones whose action records video, and lets an admin create, edit and delete such rules directly. (Changed on 29 Nov 2026; this replaces the earlier profile, diff and "owned rules" design.)

| Rule field | Values |
| --- | --- |
| Name | Free text |
| Use this rule | On or off |
| Condition | One trigger, picked from the conditions the camera offers (schedule, motion, analytics scenario, input, and so on) |
| Action | "Record video" or "Record video while the rule is active" |
| Storage | Picked from the camera's storage (SD card, network share) |
| Camera | The channel or view area, on devices with more than one |
| Stream profile | None (camera default) or one of the camera's stream profiles |
| Prebuffer | Seconds |
| Postbuffer | Seconds, for "Record video" only |

How it works:

1. **Read.** For every reachable device the backend lists action rules and action configurations and keeps those with a recording action. Nothing is cached beyond the open session.
2. **Show.** The Devices page shows everything at once, without opening a device: preview, name, model, address, firmware, storage, and under it one line per recording rule (condition, action, storage, camera, stream profile, buffers). A device without such a rule shows "No recording rule defined yet".
3. **Edit.** Adding or opening a rule shows the fields above. Save writes the rule to the camera straight away; there is no review step.
4. **Stream profiles.** The rule editor can create a stream profile on the camera (name, codec, resolution, frame rate) and selects it for the rule. Other stream settings stay at the camera's defaults.
5. **Delete.** A rule can be deleted from its editor.

Because rules are read from the camera, a rule made in the camera's own web interface appears here too and can be edited here. The app only ever shows and changes rules with a recording action; rules that send mail, switch lights and so on are neither listed nor touched.

VAPIX used: the action and event SOAP services under `/vapix/services` to list, add and remove action rules and action configurations, and `streamprofile.cgi` to list and create stream profiles. Template tokens for the two recording actions and the condition topics are read from the device at run time, not hard-coded, because they differ by model and firmware. Open point: continuous recording set up outside the rule system (the camera's own continuous recording setting) is not a rule and would not show up in this list.

**Storage and retention.** Retention is a setting of the storage, not of a rule, and it works the same for an SD card and for a network share. The camera's `disks/list.cgi` reports, for each disk including `NetworkShare`, its total and free size and its cleanup settings (`cleanuplevel`, `cleanupmaxage`, `cleanuppolicy`); the maximum age is changed through the disk's parameter group, for example `Storage.S1.CleanupPolicyActive=fifo` and `Storage.S1.CleanupMaxAge=7` for a network share ([Edge storage API](https://developer.axis.com/vapix/network-video/edge-storage-api/)). The device panel therefore shows each storage with its size and free space and one setting: keep recordings for a number of days (1 to 7000) or until the storage is full. The Devices table shows storage, size, free space and retention as columns. Adding, mounting, formatting or encrypting storage stays in the camera's own web interface.

## States and edge cases

Every pane, row and form has to say what is wrong in a few plain words and recover without a page reload. The prototype shows the states marked "shown"; the others must be handled by the real backend and player in the same style.

**Video panes.** A pane shows a spinner with a word while it works, an orange warning icon with a few words when something is wrong, and plain quiet text when there is simply nothing to show. A camera problem hides every other state.

| Situation | Pane shows | Behaviour |
| --- | --- | --- |
| Stream starting (first picture not there yet) | Spinner, "Connecting…" (shown) | Starts when the pane comes into view |
| Stream broke while playing | Last picture dimmed, spinner, "Reconnecting…" (shown) | Retries after 1, 2, 5, 10 and then every 30 seconds, without limit; picture returns on its own |
| Camera does not answer | Warning, "Camera unreachable" (shown) | Backend probes every 30 seconds; pane recovers on its own |
| Stored account refused (401) | Warning, "Wrong user or password" (shown) | No retries, to avoid locking the account; fixed by saving new credentials |
| Certificate check failed (Verify HTTPS on, or pinned fingerprint changed) | Warning, "Certificate changed" | No retries until an admin confirms the device again |
| Camera firmware below the minimum | Warning, "AXIS OS too old" | No retries |
| Host relay limit reached | Warning, "Too many streams" | Retries when another pane closes |
| Stream is H.265 or AV1 | Warning, "Codec not supported" | Live asks for H.264 explicitly, so this can only happen for recordings |
| Archive: seek or start of playback | Spinner, "Loading…" (shown) |  |
| Archive: no recording at the playhead | Quiet text, "No recording" (shown) | Playback continues; the picture returns at the next recording |
| Archive: camera has no usable storage | Warning, "No storage" (shown) |  |
| Archive: playhead reaches now | Playback pauses |  |
| Browser tab hidden |  | Streams are closed and reopened when the tab is visible again |

**Storage.** disks/list.cgi always lists the SD card slot, also when it is empty, so every state below is a state of a listed disk. A full disk is not an error: with cleanup active the camera removes the oldest recordings.

| Storage state | Devices table and device panel | Effect |
| --- | --- | --- |
| No SD card inserted / share not connected | Warning, "SD card not inserted" / "Network share not connected" (shown) | No retention setting; a rule cannot pick it; Archive panes say "No storage" |
| Not mounted | Warning, "SD card not mounted" | Same |
| Not formatted | Warning, "SD card not formatted", with advice to format it in the camera's interface (shown) | Same. The app does not format cards |
| Write-protected or encrypted without key | Warning, "SD card write-protected" | Same; existing recordings may still play |
| Failed | Warning, "SD card failed" | Same |
| Full | Normal row, usage bar in orange | Records on if cleanup is active |
| Camera has no storage at all | Warning, "No storage" | Rule editor refuses to save: "This camera has no usable storage" |
| Rule points to a storage that became unusable | Rule editor shows the error on the Storage field | Save disabled until another storage is picked |

**Other cases the backend must handle.**

- Camera clock differs from the host by more than 2 seconds: warning at verify time and on the device; timeline times are corrected by the measured offset.
- Camera address changed (DHCP): identity is the serial number; an admin edits the address, nothing else is lost.
- Same camera added twice (by address or serial): refused with the existing device's name.
- A rule or stream profile was changed or deleted in the camera's own interface: the app shows what the camera has now; saving a rule that no longer exists creates it again.
- A recording is still being written: it is listed with an open end and its bar grows up to now.
- Export range without footage: "No recording in this range"; export of a camera that goes offline mid-file: the file is marked failed, the others continue.
- Multi-add: each camera is verified and added on its own; one failure never blocks the others.
- Host camera restarts or the ACAP is restarted: the UI shows every pane as reconnecting and recovers on its own; the settings file is written atomically.
- Two admins edit at once: the last save wins; the device list is re-read after every save.
- Operator opens an admin URL: the backend answers 403 and the UI returns to the viewing page.

## Security and access

Login is the host camera's own: Apache authenticates every request before it reaches the backend, and the path prefix decides the minimum role.

| Role on the host camera | Can do |
| --- | --- |
| Operator | Open the UI, live view, timeline, playback, export; device list without addresses or credentials |
| Admin | Operator rights plus add, edit and remove devices, recording rules, stream profiles, retention and views; audit log |

Viewer accounts have no access.

- The backend binds to `127.0.0.1` only (or a Unix socket if the schema version allows it) and rejects requests that do not arrive through the proxy.
- The backend is not a generic VAPIX proxy. It forwards a fixed list of endpoints per role; anything else returns 404.
- State-changing calls check the `Origin` header against the host, as a guard against cross-site requests riding on cached browser credentials.
- Remote credentials sit in the app's `localdata` in a file readable only by the app's user. These are admin accounts, so whoever takes over the host camera controls every registered camera. Encrypting them with a key on the same device adds little; the mitigations are a dedicated account per camera and a patched host.
- Credentials are never returned by the API after saving.
- Audit log, last 1,000 entries: device added or removed, rules applied, export started.
- Anyone with admin rights on the host camera can view all registered cameras. That is the trust boundary and should be stated in the UI when the first device is added.

## Backend API and data model

All paths are relative to `/local/<appName>/`; `{id}` is the device serial or `local`.

| Method and path | Role | Purpose |
| --- | --- | --- |
| `GET ui/*` | Operator | Static frontend |
| `GET api/op/devices` | Operator | Devices with channels, state, storage, recording rules and stream profiles (no addresses for operators) |
| `WS ws/op/devices/{id}/stream` | Operator | Relay to the device's RTSP-over-WebSocket, live and playback |
| `GET api/op/devices/{id}/recordings?from&to` | Operator | Recording list for the window |
| `GET api/op/devices/{id}/export?recordingid&from&to` | Operator | Streamed MKV, one recording per request |
| `POST api/admin/discovery` | Admin | Start a search, returns candidates |
| `POST api/admin/devices/verify` | Admin | Check one address with the given account; the UI calls it once per picked camera |
| `POST`, `PUT`, `DELETE api/admin/devices[/{id}]` | Admin | Manage devices |
| `POST, PUT, DELETE api/admin/devices/{id}/rules[/{ruleId}]` | Admin | Create, change or delete a recording rule on the camera |
| `POST api/admin/devices/{id}/streamprofiles` | Admin | Create a stream profile on the camera |
| `PUT api/admin/devices/{id}/disks/{diskId}/retention` | Admin | Days a storage keeps recordings; 0 means until full |
| `GET api/admin/audit` | Admin | Audit log |

Saved views are read with GET api/op/views and changed with PUT and DELETE api/admin/views/{id}.

Live and playback share one relay endpoint; the backend never forwards a client-chosen host, only the registered address of `{id}`.

```json
{
  "version": 1,
  "devices": [{
    "id": "B8A44F000000",
    "name": "Gate north",
    "address": "192.168.1.21",
    "tlsFingerprint": "sha256:...",
    "user": "mvms",
    "secret": "...",
    "model": "...",
    "firmware": "...",
    "channels": [{ "index": 1, "name": "Gate north", "rotation": 0 }]
  }],
  "views": [{
    "id": "v1",
    "name": "Entrances",
    "tiles": [{ "channel": "B8A44F000000/1", "x": 0, "y": 0, "w": 10, "h": 20 }]
  }]
}
```

Recording rules, stream profiles, disks and retention are not stored by the app. They are read from each camera when needed, so the camera stays the single source of truth.

## Milestones

The first milestone is a spike on the one assumption everything rests on: a WebSocket through the camera's reverse proxy into Go and on to a second camera.

**Status on 29 Nov 2026.** A first backend exists in `backend/` (Go, standard library only, no WebSocket library: the relay passes the upgrade through and copies bytes). It covers devices (verify, add, edit, remove), the host camera through the VAPIX service account, storage and retention, recordings, export, recording rules and stream profiles, views, settings, WS-Discovery search and the video relay, with `go test` against a stand-in camera. The frontend has a real API client and a real player next to the fake ones. None of it has run on a camera yet. Deviations from this spec in the first version: the UI is shipped as the ACAP's static html folder instead of being served by the backend; certificate pinning is not implemented (only Verify HTTPS on or off); development mode is a command-line flag, not a build tag; live always asks for the camera's default resolution; the audit log is the system log only.

1. **Spike.** Manifest with one `http` and one `ws` proxy path, Go relay to a second camera's `/rtsp-over-websocket` with digest auth, one tile playing in the browser with an operator account. Measures host CPU and memory with 6 streams.
2. **Devices.** JSON store, manual add with verify, device list, role-split API paths.
3. **Live.** Layouts, grid and full stream settings, relay cap, error states.
4. **Recordings.** Recording list, timeline with shared playhead, playback relay, clock offset warning.
5. **Export.** Streamed MKV per channel, audit log.
6. **Discovery.** WS-Discovery and mDNS search from the host.
7. **Recording rules.** Read each camera's recording rules; create, edit and delete them; stream profiles; retention per storage.
8. **Hardening.** Endpoint allowlist review, Origin checks, TLS pinning, tests with the host on AXIS OS 12 and remote cameras on the LTS and active tracks.

Milestones 1 to 5 already replace the reference for several devices; 6 and 7 are the additions on top.

## Open questions

Decided on 29 Nov 2026: own frontend code with a look modelled on the reference; open source under AGPL-3.0; host on AXIS OS 12 or later; operator and admin roles only; WebSocket pipe without RTSP fallback; admin account stored per remote camera; host camera through the backend; one export file per recording.

Still open, all answered by the spike except the name:

- [ ] Do operator accounts reach an ACAP's reverse-proxied paths on AXIS OS 12, and does the browser reuse the camera login for the WebSocket handshake there?
- [ ] Does every supported remote firmware accept `/rtsp-over-websocket` from a non-browser client with digest auth? Cameras that do not are unsupported.
- [ ] Does the ACAP VAPIX service account cover everything needed on the host: streaming, recording list, export and rule writing?
- [ ] Product name.
