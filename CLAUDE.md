# NAVE ACAP

One ACAP on one Axis "host" camera gives a browser a small VMS for several Axis cameras: live view in
tile grids, playback of each camera's own edge recordings on a shared timeline, export, recording rules
written to the cameras, PTZ. No server, no native client. NAVE (Nano Axis VMS Edge) was called Camera VMS until
2026-11-30 (app id `cameravms` then, `nave` now). This file is the spec: the original
`Camera VMS — Spec.md` was folded into it on 2026-11-30 (it is in git history, commit e753ea6).

Sibling projects of the same owner, with the same stack and proven ACAP knowledge (read their CLAUDE.md
when a question touches the platform): `G:\metaviz` (Scene Telemetry), `G:\facoryn` (Face Verifier),
`G:\msf`, and `G:\odam` (OADM, .NET: the reference for VAPIX details: channels / view areas, PTZ,
discovery, error texts). `F:\acsui` (Rust UI kit) is the model for the playback speed dial and jump
buttons.

## Decisions

| Topic | Decision |
|---|---|
| Host | AXIS OS 12 or later (`compatibleOsVersions` min 12.0), aarch64 (armv7hf builds too). |
| Backend | Go, standard library + `godbus/dbus` (pure Go, no cgo). Listens on 127.0.0.1:2718 only. |
| UI | Vue 3 + TypeScript + Vite, embedded in the binary (`backend/ui`, `embed.FS`), served under `/local/nave/ui/` with `Cache-Control: no-store`, no ETag / Last-Modified. |
| Proxy paths | `ui`, `api/op`, `ws/op` (operator) and `api/admin` (admin), all to `http(s)://localhost:2718`. The camera forwards the whole path; the backend serves an API route only directly under `/local/nave/` (that mount check IS the role split). The UI calls `../api/...` from `ui/`. |
| `html/` | Only `redirect.html` (the Apps page's "Open"): files there are admin-only by default, so the UI cannot live there. |
| Host camera | Reached at `127.0.0.12` with the `"default"` VAPIX service account over D-Bus (`param.cgi` answers 401 to the app's own name). |
| Remote cameras | HTTPS only, digest (Basic over HTTPS when that is all they offer), admin account stored in `localdata/nave.json`. The password is only sent after a 401 with an `AXIS_<serial>` realm. |
| Channels | Every enabled view area (`Image.I<n>`, camera number n+1), as in OADM: extra view areas and quad / group views too. Name "<device> · <camera's name>" unless renamed in the device panel (decided with the user 2026-11-30). Aspect from the largest resolution, turned for 90/270. |
| Video | media-stream-library 13 (`Html5VideoPipeline`, MSE) over a byte relay; live asks `videocodec=h264` and, without a picked profile, `resolution=` the smallest of the channel's `sizes` (Properties.Image.Resolution, read with the view areas) that fills the pane (VideoTile, re-picked after a resize); a remote camera's HTTPS port is part of its address (`host:port`), video uses it too (RTSP over WebSocket), so there is no RTSP port; archive `recordingid=` + `Scale` for speed. |
| Archive | Gaps are skipped while playing; the playhead waits for video; rewind / fast forward 60, 30, 10, 5 min; speed ring 0.5x-8x around play. |
| Rules | Read from and written to the camera (action rules with a recording action); nothing stored by the app. Triggers come from `GetEventInstances`, stateless events included; a rule keeps its own message filter while its trigger is unchanged. |
| Clock drift | `time.cgi` every 10 s while a UI polls `api/op/clocks`; warning above 2 s; recording times are moved by the offset. |
| Name | NAVE (Nano Axis VMS Edge), app id `nave`. Not "Axis" in the name itself (trademark). The rename from `cameravms` makes it a new app on a camera: the old one and its data stay until removed. |
| Vendor | `acap@acs-dev.org`, vendorId `7f44c68691` (as Scene Telemetry). |

## UI shape (from the spec, still binding)

- One viewing page (Live / Archive switch bottom centre, automatic pages plus saved views, swipe or arrow
  keys, double-click enlarges a tile) and one configuration mode (Devices, Views, General) behind the
  top-right button. No top bar, no menu.
- Every screen is one surface with controls in notches cut from its edge: top left back / close, top right
  the secondary action, bottom centre the main control. Lists are full-width strips, not cards; forms are
  strips with the editable value in a pocket on the right; on/off choices are two-part pills.
- On the Devices page everything (add is the exception: a dialog) opens as a side panel beside the list.
- One accent, Axis yellow `#ffcc33` with black text; recordings and storage bars blue; delete red.
  Icons: Material Design Icons from `@mdi/js` only, nothing loaded from the network.
- Digital zoom on non-PTZ tiles (live and archive): wheel zooms around the pointer up to 8x, drag pans, a
  badge top right resets; it is a CSS transform on the tile's `.box`, and a settled live zoom raises the
  fitted resolution. PTZ tiles keep the wheel for nothing (the camera's own zoom is on the pad).
- Views are built on a 20 x 20 grid. Per-browser settings (theme, fit, diagnostics, tile sound / profile)
  live in localStorage; Verify HTTPS is app-wide and admin-only.

## States every pane, row and form must show

A pane shows a spinner with a word while it works, an orange warning with a few words when something is
wrong, quiet text when there is simply nothing to show. A camera problem hides every other state.

| Situation | Pane shows | Behaviour |
|---|---|---|
| Stream starting | "Connecting…" | starts when the pane is shown |
| Stream broke | last picture dimmed, "Reconnecting…" | retries after 1, 2, 5, 10, then every 30 s; archive resumes where it broke |
| Camera unreachable | "Camera unreachable" | device poll every 30 s, recovers on its own |
| Stored account refused | "Wrong user or password" | no retries (account lockout) until new credentials are saved |
| Certificate check failed | "Certificate changed" | only with Verify HTTPS on |
| Archive: seeking / starting | "Loading…" | |
| Archive: no recording at the playhead | "No recording" (quiet) | playing skips to the next clip |
| Archive: no usable storage | "No storage" | |
| Archive: playhead reaches now | | playback pauses |
| Tab hidden | | streams close and reopen when it shows |

Storage (disks/list.cgi always lists the SD slot): not inserted / share not connected, not mounted, not
formatted, write-protected, failed are warnings with advice to fix it in the camera's own interface; full
is a normal row with an orange bar. An empty SD slot is hidden when another storage works. A rule cannot
pick an unusable storage; a camera without usable storage cannot get a rule.

Other cases: a camera's identity is its serial (an address change is an edit, not a new device); the same
camera added twice is refused with the existing name; rules changed in the camera's interface show as the
camera has them; a recording still being written grows up to now; export of a range without footage says
"No recording in this range"; two admins: last save wins, the list is re-read after every save; an
operator opening an admin URL gets 403.

## Security and access

- Login is the host camera's own (Apache in front of every request). Operator: live, archive, export,
  device list without addresses or accounts. Admin: everything else. Viewer accounts have no access.
- The role is the proxy path: admin routes are served only through `api/admin` (mount check in
  `handler()`); a route reached through another path is 403. State-changing requests and WebSocket
  upgrades must come from the host's own origin.
- The backend is not a generic VAPIX proxy: fixed calls only, and only to the registered address of a
  device id; never a client-chosen host or path.
- Remote passwords are stored in `localdata` (readable by the app only) and never returned by the API.
  Whoever controls the host camera controls the registered cameras: the add dialog says so.

## Backend API (under `/local/nave/`)

| Role | Routes |
|---|---|
| operator | `GET api/op/devices` (no addresses / accounts), `views`, `settings`, `clocks`, `recordings?channel=`, `export/list`, `export/file`; `GET ws/op/stream/{id}` (relay, live and playback); `POST api/op/devices/{id}/ptz`, `GET .../ptz/presets?channel=` |
| admin | `GET api/admin/ping`, `devices`, `devices/{id}/conditions`; `POST discovery`, `devices/verify`, `devices`, `devices/{id}/rules`, `devices/{id}/streamprofiles`; `PUT devices/{id}` (name, account, channel `labels`), `devices/{id}/disks/{disk}/retention`, `views/{id}`, `settings`; `DELETE devices/{id}`, `devices/{id}/rules/{rule}`, `views/{id}` |

A channel id is `<serial>/<VAPIX camera number>`; `{id}` is the serial.

## Where things are

```
backend/            the ACAP app folder (goxisbuilder -appdir backend): package main + manifest.json,
                    LICENSE, html/redirect.html, ui/ (built UI, git-ignored except .gitkeep)
  api.go            server, routes, mount / Origin checks, devices, recordings, export, settings
  vapix.go          VAPIX reads: device info, params, disks, retention, recordings, stream profiles
  viewareas.go      channels = view areas (parse Image / Properties.Image)
  rules.go          action / event SOAP: conditions, recording rules, save / delete
  relay.go          WebSocket relay to /rtsp-over-websocket
  digest.go         camera HTTP client (digest / Basic, TLS, error classes)
  local.go          host camera: service account over D-Bus
  clock.go          clock drift checks;  ptz.go  PTZ;  discover.go mdns.go mcast_*.go  discovery
  adddevice.go      verify / add flow and its messages;  store.go  the JSON store;  ui.go  embedded UI
src/
  api/types.ts      THE contract between UI and backend;  real.ts  fetch client;  fake.ts  fake data
  pages/            ViewPage (live / archive), Config* pages, side panels, AddDevice dialog
  components/       VideoTile, Timeline, SpeedDial, PtzControls, TriggerPicker, SelectBox, Field, ...
  video.ts          the real player;  player.ts  play state;  store.ts  app state + helpers
  settings.ts       per-browser settings (localStorage)
Dockerfile          goxisbuilder's v1.3.1 Dockerfile + the manifest schema 2.2.0 copy
.github/            CI: check (vue-tsc, go vet, go test) and build for aarch64 + armv7hf with goxisbuilder;
                    a v* tag makes a release with both .eap; Dependabot: grouped security updates only
LICENSE             the repository: AGPL-3.0-only (full text)
backend/LICENSE     the ACAP's licence file in the .eap: AGPL notice + every bundled component's notice
                    and licence text. Keep it in step when dependencies change (go version -m on the
                    binary; media-stream-library bundles Node polyfills, see its source map)
build.ps1 deploy.ps1  build with goxisbuilder into build/; install on the camera from .env
```

## Build, test, deploy

- `go vet ./... ; go test ./...` (from the project root; `go.mod` is at the root because goxisbuilder's
  Dockerfile wants it there). `npx vue-tsc --noEmit` type-checks the UI (unused locals are errors).
- Fake data (`src/api/fake.ts`) shows every state: "Loading dock" drops for 5 s every 40 s
  (Reconnecting), "Reception" is unreachable, "Back office" has a wrong password, "Parking east" has no SD
  card, "Yard" an unformatted one; in the add dialog 192.168.1.36 refuses the account, 192.168.1.1 is not
  Axis, 192.168.1.200 does not answer. `?role=operator` shows the operator view. Arrow keys / swipe change
  the page, double-click enlarges a tile, Space plays / pauses in Archive.
- `npm run dev` = UI with fake data. Real cameras without an ACAP: `cd backend; go run . -dev -data dev.json`
  plus `VITE_BACKEND=http://localhost:2718` in `.env.local` (dev.json holds passwords, git-ignored).
- `.\build.ps1` (Node, Docker, `go install github.com/Cacsjep/goxisbuilder@latest`; SDK 12.5.0) builds the
  UI, embeds it and writes `build\*.eap`. `.\deploy.ps1` reads `.env` (CAMERA, CAMERA_USER, CAMERA_PASS;
  never committed): allows unsigned apps, stops, uploads (10 min timeout), starts.
- Dev host camera: 10.0.0.48 (P3265-V, AXIS OS 12.11). App at `https://10.0.0.48/local/nave/ui/`, log at
  `/axis-cgi/admin/systemlog.cgi?appname=nave`.
- UI checks in a browser without the Chrome extension: headless Edge over CDP
  (`msedge --headless=new --ignore-certificate-errors --remote-debugging-port=9334 --remote-allow-origins=*
  --user-data-dir=<scratch>`), answer the camera's login with `Fetch.authRequired`, and click with
  `Input.dispatchMouseEvent`, not `element.click()` (see the rules below).

## Rules that already cost a debugging session

- **A child component's root element gets the parent's scoped styles.** A tile with the class `menu`
  took ViewPage's `.menu` (the Views dropdown, absolute top left) and jumped to 232x12. Give root
  classes of components specific names (`menu-open`), and check new ones against the parent's styles.
- **Test clicks with real mouse events.** A script `click()` opened the profile menu while a real click
  did not (a pointerleave during the menu's insertion closed it). Close menus on an outside
  pointerdown / Escape, never on pointerleave.
- **The player library never starts the element and sets `src` late.** The `<video>` stays mounted (a
  `v-if` removed it in gaps and the next clip never started), autoplays muted, and is played again on
  `onSourceOpen`. Close a pipeline that is stopped before its socket opened when `ready` resolves.
- **A new source in the same `<video>` flashes black.** A tile has two stacked video elements; a live
  stream that changes while playing (resolution, profile, sound) starts in the back one and swaps to the
  front on its first picture (`switchTo` in VideoTile). Archive and broken streams restart in place.
- **Recordings arrive at 1x** unless `PLAY` carries `Scale: <speed>`; the camera honours it (4x measured).
- **The camera forwards the full proxy path**; a target with a sub-path is wrong. Keep targets at the root.
- **AXIS OS blocks a client** for minutes after about 5 requests to the same URL in 30 s when
  `System.PreventDoSAttack` is on (10.0.0.48 has it on). Six requests to one path with different queries
  in a second were not blocked, so the whole URL counts. Read several param groups in ONE `param.cgi`
  call (comma list); PTZ counts equal requests only for protected cameras; scripts stay slow.
- **An interrupted upload removes the app.** Installing takes over 2 minutes when the camera is busy;
  `deploy.ps1` waits 10.
- **`curl -F` wants a relative path on Windows**; WebSocket tests need `--http1.1` and Basic auth.
- **A camera can claim PTZ and refuse it** ("PTZ disabled": digital PTZ off on a fixed camera): that is
  "no PTZ", not an error toast.
- **An empty SD slot is not a fault** when another storage works (a network share).
- **Hash-only navigation does not reload a page**: after a deploy, reload explicitly before testing.
- **Patch scripts**: the Bash tool mangles quotes and backslashes in heredocs (`\b` became a backspace in
  README once). Put larger patches in a .py file and run it with `python -I`.

## Status (2026-11-30)

A full review (backend, live / archive, configuration; three independent passes) was done on 2026-11-30
and every confirmed finding fixed: role guard for admin editors, camera errors without addresses,
no retries on a refused account, the password only to the camera's own AXIS_<serial> realm, no
redirects, pacing per camera and URL when PreventDoSAttack is on, rule saves that keep a rule's other
conditions and stream options, a synced store with a .bak, playback that restarts at the playhead,
Export without blanking, open recordings that grow, codec check.

Done and checked on 10.0.0.48 with an admin account: install, proxy paths and role split, host camera,
live view with snapshot / sound / stream profile / diagnostics overlay, archive playback across clips and
gaps, speed 0.5x-8x, jumps, timeline, recording rules with the trigger dialog, clock drift, storage
states, view-area channels with renaming, the add dialog's discovery (found the cameras on the LAN).

Not checked yet: an operator account through the proxy, PTZ on a mechanical PTZ camera, adding a
discovered camera end to end, export downloads in a browser, sound.

Open (from the original spec): export file names `device_channel_start_end.mkv` and marking the files of
a camera that went offline as failed; certificate pinning on first use (today only Verify HTTPS on/off);
an audit log of device, rule and export actions (today the system log); "AXIS OS too old", "Too many
streams" and "Codec not supported" as pane states; mDNS search is built but unproven on real networks.

## Website and changelog

- `website/` is an Astro site in the app's own look (black surface, notches, strips, yellow accent; tokens
  copied from `src/style.css`). `cd website; npm install; npm run dev` (or `npm run build; npx astro preview`)
  shows it at `http://localhost:4321/nave/`. Published by `.github/workflows/pages.yml` to
  https://cacsjep.github.io/nave/ on pushes to `website/` or `CHANGELOG.md` and after a release build.
- Downloads: the latest GitHub release is read at build time and again in the browser (`src/lib/release.ts`).
  One row per architecture, matched by file name `NAVE_<tag>_<arch>.eap`; a signed build named
  `NAVE_<tag>_<arch>_signed.eap` wins and gets a "Signed" badge (signed releases are planned).
- Screenshots in `website/public/screens/` are taken from the fake data (never from real cameras: they show
  people and homes). Retake them with headless Edge against `npm run dev` when the UI changes.
- `CHANGELOG.md` (Keep a Changelog) is the one text for the site's changelog page and the release notes:
  new entries under `## [Unreleased]`, one plain line each (what the user gets). A release renames that
  section to `## [x.y.z] - date` and tags `vx.y.z`; the release job copies that section into the release.

## Committing

Commit only when the user asks. Never commit `.env`, `backend/dev.json`, `build/`, `backend/ui/*`.
End commit messages with the attribution line the session gives.
