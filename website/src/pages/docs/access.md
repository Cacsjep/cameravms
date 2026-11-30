---
layout: ../../layouts/Doc.astro
title: Accounts and security
description: Who can see and change what, and what the app keeps.
---

Camera VMS has no user accounts of its own: you log in with the **host camera's** accounts.

| Role on the host camera | Can |
| --- | --- |
| Operator | Live view, playback and export; the Devices list without addresses or accounts; views and General settings to look at. |
| Admin | Everything: add, edit and remove cameras, recording rules, stream profiles, retention, views and settings. |
| Viewer | No access. |

## What the app keeps

- The list of cameras with the account for each, views and settings, in the app's own storage on the host
  camera. Passwords are never sent back to the browser.
- Nothing else: video and recordings stay on the cameras.

> Anyone who is an admin on the host camera can reach every camera added to the app. Use a dedicated account per
> camera, and keep the host camera's firmware up to date.

## Connections

- The browser talks only to the host camera, over its own HTTPS and login.
- The host talks to each camera over HTTPS. The password goes only to devices that identify themselves as that
  Axis camera, and redirects are not followed.
- Requests that change something must come from the host camera's own page, so another web site cannot use your
  login.
