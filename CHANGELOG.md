# Changelog

Notable changes to NAVE, newest first. Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
versions: [Semantic Versioning](https://semver.org/). New changes go under **Unreleased**; a release renames that
section to its version and date. Each entry is one short line in plain words (what the user gets, not how).

## [Unreleased]

## [0.1.3] - 2026-11-30

### Fixed

- NAVE opens in dark mode again: it no longer takes over the theme and tile settings of another app on the same camera.

## [0.1.2] - 2026-11-30

### Added

- Live tiles without a stream profile get the smallest resolution that fills them, so small tiles use less bandwidth.
- An HTTPS port field in a camera's panel.
- Digital zoom on cameras without PTZ: mouse wheel over a tile, drag to move, in Live and Archive.
- An app icon: a yellow N, in the browser tab and on the website.

### Changed

- Changing a live stream (zoom, tile size, profile, sound) no longer flashes black: the new stream takes over once it shows a picture.

## [0.1.1] - 2026-11-30

### Changed

- The app is now called NAVE. It installs as a new app: add your cameras again and remove Camera VMS.

### Fixed

- The host camera no longer goes missing from the device list right after the app starts.

## [0.1.0] - 2026-11-30

### Added

- Live view in tile grids across several Axis cameras, with automatic pages and saved views.
- Snapshot, sound and stream profile on every live tile, and an optional stream details overlay.
- PTZ controls on PTZ cameras: hold an arrow to move, zoom, home and presets.
- Archive: every camera's own recordings on one timeline, played together, with gaps skipped.
- Archive: speed ring around play from 0.5x to 8x, jumps of 5, 10, 30 and 60 minutes, previous and next clip.
- Export of a marked time range, for all tiles or the ones you pick.
- Add cameras by network search or by address, several at once with one account.
- Recording rules read from each camera and written back, with a searchable list of the camera's events.
- Retention per SD card or network share.
- Cameras with several sensors or view areas show one channel per view area, and channels can be renamed.
- A warning on cameras whose clock is more than 2 seconds off; recording times are corrected.
- Operator and admin access with the host camera's own accounts.
