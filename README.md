# Camera VMS UI (fake data)

UI prototype for the Camera VMS ACAP. It runs on fake data only; no camera or backend is needed.

    npm install
    npm run dev

Then open http://localhost:5173. Add `?role=operator` to the URL to see the read-only operator view.

- `src/api/types.ts` is the contract between UI and backend.
- `src/api/fake.ts` implements it in memory. Replace it in `src/api/index.ts` when the Go backend exists.
- Arrow keys or swipe change the page or view. Space plays or pauses in Archive.
- In Archive the watched time stays at the centre: drag the timeline to move through time, scroll to zoom, click the time to pick a date. Export lets you drag a range and export it.
- Configuration → Devices: click a camera to edit it and its recording rules in the side panel. The plus button opens the Add cameras dialog: Discover lists what the network search found, Manual takes typed or pasted addresses; both share one account and verify six at a time. In the fake network, 192.168.1.36 refuses the account, 192.168.1.1 is not an Axis device and 192.168.1.200 does not answer.
- Live tiles: on hover, snapshot (JPEG), sound on/off (cameras with audio) and the stream profile (remembered per
  browser and camera); PTZ cameras get a pad (hold an arrow to move, zoom, home, presets). Configuration → General →
  Video diagnostics shows resolution, frame rate, codec and bitrate on every tile.
- Archive: rewind / fast forward by 60, 30, 10 or 5 minutes, previous / next clip, and a speed ring around play
  (0.5× to 8×: drag, click, wheel or arrow keys; the camera is asked for the speed with RTSP "Scale"). Gaps
  between clips are skipped while playing.
- A camera's channels are its enabled view areas (VAPIX `Image.I<n>`, as in OADM): extra view areas and quad /
  group views are channels too, named "<device> · <camera's name>" unless renamed in the device panel.
- Devices shows an orange clock on a camera whose clock differs from the host by more than 2 s (checked every
  10 s while the app is open); recording times are corrected by the measured offset.
- The rule editor's Trigger opens a search over the events the camera offers right now.
- `_to_delete/` holds files that are no longer used; delete it.

The camera icon is "cctv" from Lucide (ISC licence); all other icons are our own.

## States to try in the fake data

- Live: every pane shows "Connecting…" first. "Loading dock" breaks for 5 seconds every 40 seconds to show "Reconnecting…".
- "Reception" is unreachable, "Back office" has a wrong stored password.
- "Parking east" has no SD card, "Yard" has an unformatted one: see the Devices table, the device panel, the rule editor and Archive ("No storage").
- The fake player lives in `src/player.ts`; the real one must report the same three states.

## Real cameras

The backend is in `backend/` (Go, standard library only). `npm run dev` on its own still uses fake data.

**Fastest test, no ACAP build.** The backend runs on the PC and talks to real cameras:

    npm install                      # once, for the video player
    go test ./...
    cd backend
    go run . -dev -data dev.json     # listens on 127.0.0.1:2718

In a second terminal create `.env.local` with `VITE_BACKEND=http://localhost:2718`, then `npm run dev`
and add a camera in Configuration → Devices. `dev.json` holds the camera passwords; it is ignored by git.
In this mode there is no host camera and no network search across subnets other than the PC's own.

**On a camera.** `.\build.ps1` builds the UI, embeds it in the backend and builds the `.eap` into `build/`
with [goxisbuilder](https://github.com/Cacsjep/goxisbuilder) (SDK 12.5.0, aarch64; `-Arch armv7hf` for older
cameras). It needs Docker and `go install github.com/Cacsjep/goxisbuilder@latest`. `backend/` is the app
folder (main package, `manifest.json`, `LICENSE`, `html/`); `go.mod` sits at the project root because
goxisbuilder's Dockerfile expects it there. Put the camera into `.env` (see `.env.example`, never
committed), then `.\deploy.ps1` allows unsigned apps, stops the old version, installs and starts it.

- The app is at `https://<camera>/local/cameravms/ui/`, for operators and admins. The Apps page's "Open"
  goes to `redirect.html`, which waits for the backend and forwards there.
- Reverse-proxy paths, each with its own minimum role: `ui`, `api/op`, `ws/op` (operator) and `api/admin`
  (admin). The camera forwards the whole path, so the backend only serves an API route that sits directly
  under `/local/cameravms/`; `ui/api/admin/...` (through the operator path) gets 403.
- The UI is served by the backend because files in the package's `html/` folder are admin-only by default.
  Only `redirect.html` lives there.
- The host camera is reached at `127.0.0.12` with the `"default"` VAPIX service account, fetched over D-Bus
  in pure Go. Under the app's own name, `param.cgi` answers 401.
- Manifest schema 2.2.0 (needed for `compatibleOsVersions`, AXIS OS 12 and later). SDK 12.5 bundles schemas
  up to 1.7.4 only, so the `Dockerfile` (goxisbuilder's, plus one line) copies
  `application-manifest-schema-v2.2.0.json` into the SDK; the build's "Unknown Schema version" line is harmless.
- Vendor and `vendorId` are the same as Scene Telemetry's (`acap@acs-dev.org`, `7f44c68691`).
- Scripts talking to a camera: at most about 4 requests to the same URL in 30 seconds, or AXIS OS blocks
  the client for minutes ("Forbidden" on every page).

**Checked on 10.0.0.48 (P3265-V, AXIS OS 12.11.147, 30 Nov 2026), admin account:** the package installs
unsigned and runs; the host camera is found with the "default" service account over D-Bus; through the
camera's web server `redirect.html`, `ui/`, `api/op/*` and `api/admin/*` answer, and `ui/api/admin/*` gets 403;
the WebSocket at `ws/op/stream/<id>` upgrades (HTTP/1.1, the camera offers Basic auth over HTTPS) and RTSP
OPTIONS and DESCRIBE pass through the relay to the camera's `/rtsp-over-websocket` (H.264 in the SDP).

**Still open:** an operator account through the proxy paths, the player in a browser (media-stream-library
13), a second camera as a remote device, and the recording-rule SOAP calls.
