---
layout: ../../layouts/Doc.astro
title: Playback and export
description: Play every camera's own recordings on one timeline, and export a time range.
---

Switch to **Archive** at the bottom. The tiles now play recordings, and the timeline with the playback controls
appears above the switch. Recordings stay on each camera's SD card or network share; nothing is copied to the
host.

![Archive with the timeline](/cameravms/screens/archive.png)

## The timeline

- The watched time stays in the **centre**: drag the timeline to move through time, scroll to zoom from one hour
  to 30 days.
- Each camera has its own track. Blue is continuous recording, yellow marks event recordings.
- Point at a tile to highlight its track, and the other way round.
- Click the **time** at the left to pick a date and time.

## Playing

| Control | What it does |
| --- | --- |
| Play / pause | The big button, or <kbd>Space</kbd>. |
| Speed ring | Drag around the play button, click a point on the ring, or scroll over it: 0.5×, 1×, 2×, 4×, 8×. With the play button focused, the arrow keys change the speed too. |
| ⏪ 60 · 30 · 10 · 5 | Jump back that many minutes. |
| 5 · 10 · 30 · 60 ⏩ | Jump forward; never past now. |
| ⏮ ⏭ | Previous or next recording. |

While playing, time without any recording is **skipped**: event recordings of a few seconds with long pauses in
between play one after the other. All tiles play from the same time; playback pauses when it reaches now.

## Export

![Export: mark a range on the timeline](/cameravms/screens/export.png)

1. Press **Export**. A range appears on the timeline.
2. Drag its ends to the start and end you want.
3. Optional: tap tiles to export only those cameras. With none picked, every tile with footage in the range is
   exported.
4. Press **Export** again. Your browser downloads one MKV file per recording in the range.

**Cancel** leaves export without downloading anything.
