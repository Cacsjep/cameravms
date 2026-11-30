---
layout: ../../layouts/Doc.astro
title: Recording rules
description: Decide when each camera records and where, with the camera's own rules.
---

Camera VMS keeps no recording settings of its own: it reads the camera's **action rules** that record video and
writes them back. A rule made in the camera's own interface shows up here and can be edited here.

Open a camera in Configuration, Devices. Its rules are listed in its panel; the plus button adds one.

![A recording rule](/cameravms/screens/rule.png)

## The fields

| Field | Meaning |
| --- | --- |
| Name | Free text. |
| Rule On / Off | Off keeps the rule but stops it recording. |
| Trigger | The event that starts the recording. Click it to search the camera's events (below). |
| Action | **Record video** records from the trigger, plus the postbuffer. **Record video while the rule is active** records as long as the event lasts; only for events with an on and off state. |
| Storage | SD card or network share. Only storage the camera can use right now is offered. |
| Camera | The view area, on cameras with several. |
| Stream profile | The camera's default stream, or one of its stream profiles. The plus button creates a new profile on the camera. |
| Prebuffer, postbuffer | Seconds before and after the event. |

**Save** writes the rule to the camera at once. To delete it, press the red button at the top twice.

## Pick the trigger

![Searching the camera's events](/cameravms/screens/trigger.png)

The list is read from the camera when you open it, so events of apps installed since are there too. Type any
word to filter; events are grouped by where they come from. Events marked **Starts only** have no on and off
state (a pulse, a plate read): they can start a recording, not hold one.

> **Record continuously**: use a schedule as the trigger (UserAlarm, Scheduled event) with **Record video while
> the rule is active**.

## Rules made on the camera

Saving a rule made in the camera's own interface keeps what this editor does not show: its other conditions, the
filter of its trigger (for example which schedule or which input port), and its own stream settings as long as
you keep the same stream profile.
