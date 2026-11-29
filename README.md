# Camera VMS UI (fake data)

UI prototype for the Camera VMS ACAP. It runs on fake data only; no camera or backend is needed.

    npm install
    npm run dev

Then open http://localhost:5173. Add `?role=operator` to the URL to see the read-only operator view.

- `src/api/types.ts` is the contract between UI and backend.
- `src/api/fake.ts` implements it in memory. Replace it in `src/api/index.ts` when the Go backend exists.
- Arrow keys or swipe change the page or view. Space plays or pauses in Archive.
- In Archive the watched time stays at the centre: drag the timeline to move through time, scroll to zoom, click the time to pick a date. Export lets you drag a range and export it.
- Configuration → Devices: click a camera to edit it and its recording rules in the side panel. The plus button searches the network; pick several cameras, verify and add them in one go. In the fake network, 192.168.1.36 refuses the account, to show a failed check.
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
    cd backend
    go test ./...
    go run . -dev -data dev.json     # listens on 127.0.0.1:2718

In a second terminal create `.env.local` with `VITE_BACKEND=http://localhost:2718`, then `npm run dev`
and add a camera in Configuration → Devices. `dev.json` holds the camera passwords; it is ignored by git.
In this mode there is no host camera and no network search across subnets other than the PC's own.

**On a camera.** `.\build.ps1` builds the UI, the backend for aarch64 and the `.eap` (needs Docker for the
ACAP SDK image; change `-Sdk` if your image tag differs). Copy `.env.example` to `.env`, fill it in, then
`.\deploy.ps1` installs and starts it. The app is at `https://<camera>/local/cameravms/index.html`.

**Not tested on a camera yet.** Everything below was written without access to a device and needs a first run:
the manifest (schema version, reverse proxy paths), the host camera's service account (read with `gdbus`),
the video relay through the camera's reverse proxy, the player (media-stream-library 13), and the
recording-rule SOAP calls. The backend's own logic is covered by `go test` against a stand-in camera.
