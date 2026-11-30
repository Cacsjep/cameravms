---
layout: ../../layouts/Doc.astro
title: Cameras
description: Add cameras, edit them, name their channels and set how long they keep recordings.
---

Go to **Configuration** (top right), **Devices**. Every camera is one row: name, address, model, AXIS OS, storage
with its use, how long recordings are kept, and the number of recording rules.

![The Devices page](/nave/screens/devices.png)

## Add cameras

Press the **plus** button at the top right. The dialog has two tabs that share one account at the bottom.

![Discover tab](/nave/screens/add-discover.png)

- **Discover** lists the Axis cameras the host found on its own network (cameras already added are left out).
  Type in the search field to filter by model, address or serial; **Select All** picks what is shown.
- **Manual** takes addresses: one per row, or paste a list. Use `address:port` for a port other than 443.

![Manual tab](/nave/screens/add-manual.png)

Enter the **user and password** the app should use on these cameras (an admin account, so it can read recordings
and write rules), then press **Verify**. Each camera is checked, six at a time, and its row shows the AXIS OS
version or what went wrong. **Add** then adds every camera that passed. Cameras that failed stay in the dialog:
correct the account and verify again.

> The password is only sent to devices that identify themselves as Axis cameras. A dedicated account per camera,
> used only by this app, keeps access easy to take back.

## Edit a camera

Click a row to open its panel on the right:

![A camera's panel](/nave/screens/device.png)

- **Name, address, HTTPS port, user, password**: leave the password empty to keep the stored one. A changed
  address, port or account is checked before it is saved. Video comes over the HTTPS port too, so there is no
  RTSP port to set.
- **Open camera interface** opens the camera's own web interface, for everything this app does not do
  (formatting an SD card, network shares, firmware).
- **Channels**: a camera with several sensors or view areas has one channel per view area, named
  "camera · view area". Type a name to replace it; leave it empty for the default. View areas enabled on the
  camera later show up the next time you save the camera.
- **Storage**: for each SD card and network share, **Keep recordings** for a number of days (1 to 7000) or
  **Until full**. An empty SD slot is not shown when the camera records to a network share.
- **Recording rules**: see [Recording rules](/nave/docs/rules/).

To remove a camera, press the red button at the top of the panel twice. Its recordings and rules stay on the
camera.

## Warnings in the table

| Warning | What to do |
| --- | --- |
| SD card not inserted, not formatted or not mounted | Fix it in the camera's own interface. Until then the camera cannot record to it. |
| Network share not connected | Check the share in the camera's own interface. |
| Orange clock before the name | The camera's clock is more than 2 seconds off the host's. Set up NTP on the camera. Recording times are corrected meanwhile. |
| No answer from the camera | Check power and network. |
| The camera refused the user or password | Enter the current account in the panel. The app does not retry on its own, so the camera does not lock the account. |
