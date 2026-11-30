---
layout: ../../layouts/Doc.astro
title: Live view
description: Watch every camera in tile grids, on automatic pages or in your own views.
---

![Live view with six cameras](/cameravms/screens/live.png)

## Pages and views

All cameras are shown on **automatic pages**: up to four on one page, otherwise six per page. Change the page with
the arrow keys <kbd>←</kbd> <kbd>→</kbd> or by swiping. The button at the top left lists the pages and your saved
[views](/cameravms/docs/views/); pick one to jump to it.

**Double-click** a tile to see that camera alone; double-click again or press <kbd>Esc</kbd> to go back.

A camera with several sensors or view areas shows one tile per view area.

## Tile controls

Point at a tile to show its controls at the bottom right:

| Control | What it does |
| --- | --- |
| Snapshot | Saves the current picture as a JPEG, named after the camera and the time. |
| Sound | Turns the camera's sound on or off. Only on cameras with audio. |
| Stream profile | Picks one of the camera's stream profiles for this tile, or the camera default. |

Sound and stream profile are remembered per browser and camera.

**Stream details**: turn on Configuration, General, **Video diagnostics** to see the resolution, frame rate, codec
and bitrate on every tile.

## PTZ

On a PTZ camera the live tile has a pad at the bottom left:

- **Hold** an arrow to move; let go to stop. The arrow keys work too when the pad has focus.
- **+** and **−** zoom one step.
- The middle button goes to the home position; the list button opens the camera's presets.

> On cameras that block repeated requests (AXIS OS "Prevent DoS attack"), a few presses per 30 seconds is the
> limit; the app says so when you reach it.

## What a tile says

| Message | Meaning |
| --- | --- |
| Connecting… | The stream is starting. |
| Reconnecting… | The stream broke; the last picture stays dimmed while it tries again on its own. |
| Camera unreachable | No answer from the camera. It comes back on its own when the camera does. |
| Wrong user or password | The stored account was refused. Enter the current one in the camera's panel. |
| Codec not supported | The camera sends H.265 or AV1; the browser plays H.264 only. |
