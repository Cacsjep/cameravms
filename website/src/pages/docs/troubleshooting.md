---
layout: ../../layouts/Doc.astro
title: Troubleshooting
description: What a message means and what to do about it.
---

| You see | Do this |
| --- | --- |
| Camera unreachable | Check power and network. The app tries again every 30 seconds. |
| Wrong user or password | Open the camera in Configuration, Devices and enter the current account. The app does not retry with the old one for 10 minutes, so the camera does not lock it. |
| Certificate changed | Verify HTTPS is on and the camera's certificate is not trusted by the host. Install a trusted certificate on the camera, or turn Verify HTTPS off. |
| No storage | The camera has no usable SD card or network share. See the warning in the Devices table. |
| No recording | Nothing was recorded at that time. Check the camera's [recording rules](/cameravms/docs/rules/). |
| Codec not supported | The recording or stream is H.265 or AV1. Use an H.264 stream profile. |
| Orange clock in Devices | The camera's clock is off. Set up NTP on the camera. |
| "Takes only a few PTZ commands in 30 seconds" | The camera blocks repeated requests (Prevent DoS attack). Wait a moment. |
| Every page says Forbidden | The camera blocks your computer for a few minutes after too many requests or failed logins. Wait, then reload. |

## The app's log

Admins can read it at `https://<host camera>/axis-cgi/admin/systemlog.cgi?appname=cameravms`, or in the camera's
web interface under Apps, Camera VMS, App log.

## Still stuck

Open an issue on [GitHub](https://github.com/Cacsjep/cameravms/issues) with the camera models, AXIS OS versions
and the app's log.
