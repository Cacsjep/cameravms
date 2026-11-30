---
layout: ../../layouts/Doc.astro
title: Install
description: Put NAVE on one Axis camera, open it, and add the others.
---

## What you need

- **One host camera** with AXIS OS 12 or later. It runs the app; you open the app in a browser on this camera.
- **The other cameras**: Axis cameras the host can reach over the network (HTTPS). They need no app.
- **An admin account** on the host camera to install the app, and an admin account on each other camera, which the
  app keeps to reach it.

Use the `aarch64` package for ARTPEC-8, ARTPEC-9 and CV25 cameras, `armv7hf` for ARTPEC-7.

## Install the app

1. Download the `.eap` for your camera from the [download section](/nave/#download).
2. Open the host camera's web interface and go to **Apps**.
3. Click **Add app**, pick the `.eap` and install it.
4. Start **NAVE**.

## Open it

Click **Open** on the app, or go to `https://<camera>/local/nave/ui/`. Log in with the host camera's own
account: admins can change everything, operators can watch and export.

> Bookmark `https://<camera>/local/nave/ui/`. Operators cannot open the Apps page, but they can use this
> address.

## First steps

1. The host camera itself is already there. Go to **Configuration** (top right), **Devices**, the plus button,
   to [add your other cameras](/nave/docs/cameras/).
2. Check each camera's storage and [recording rules](/nave/docs/rules/), so every camera records.
3. Optional: build [views](/nave/docs/views/) for the cameras you watch together.

## Update and remove

Install a newer `.eap` over the old one; cameras, views and settings stay. Removing the app removes its list of
cameras and views. Recordings and rules stay on the cameras.
