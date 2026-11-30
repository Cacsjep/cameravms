# Camera VMS

An ACAP that turns one Axis camera into a small VMS for several Axis cameras: live view, playback of
each camera's own recordings on one timeline, export, recording rules and PTZ, in the browser, with the
host camera's own login. Needs AXIS OS 12 or later.

## Try it

    npm install
    npm run dev          # UI with fake data at http://localhost:5173

## Build and install

    .\build.ps1          # .eap for aarch64 into build\ (-Arch armv7hf for older cameras)
    .\deploy.ps1         # installs it on the camera named in .env (see .env.example)

Then open `https://<camera>/local/cameravms/ui/`. Building needs Node, Go, Docker and
[goxisbuilder](https://github.com/Cacsjep/goxisbuilder); GitHub Actions builds both architectures.

## Website

`website/` holds the project page with downloads and the changelog (`CHANGELOG.md`):
`cd website; npm install; npm run dev`.

## More

`CLAUDE.md` describes the design, the decisions and how to develop and test.

## Licence

AGPL-3.0-only, see `LICENSE`. The licences of the bundled open source components are in
`backend/LICENSE`, which ships inside the `.eap`.
