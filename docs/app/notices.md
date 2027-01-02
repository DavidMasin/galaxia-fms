---
title: Notices on the phone
description: What the Galaxia app tells you while it is open, why a locked phone hears nothing until it is set up, and what each of the two ways needs.
---

# Notices on the phone

Galaxia keeps one list of what needs a person: a laptop that waits, a low battery, a robot that is not heard, a field device that does
not answer. This page says when your phone tells you, for everybody who carries one at the field.

![Two phone screens. Notices: a low battery and a computer that asked to be let in, both over. Notices on this phone: while Galaxia is closed or the phone is locked, it tells you nothing](../images/app/notices.jpg)

## While the app is open

Nothing has to be set up. A new notice shows over the **Stop** bar for 12 seconds, on whichever screen you are, and the phone shakes. Press it to open
the screen where you can do something about it. The list stays under **More → Notices**, and the number on **More** counts what is new to you.

You hear only of what your account may see. [Notices](../notices.md) has the whole table: what, when, and who is told.

> [!WARNING]
> A notice stops no robot and lets nobody in. That none comes does not mean that all is well.

## While the phone is locked

**As the app is built today, a locked phone hears nothing**, and neither does one on which the app is closed. Keep the app open. During a run of
practice and on the side screen it keeps the phone awake by itself.

There are two ways to change that, both for iPhones. Both are switched off in the app's source, and each has to be set up by whoever builds the app:

| | Over the field's own Wi-Fi | Through Apple |
|---|---|---|
| **Internet** | Not needed | Needed, at the field and on the phone |
| **What leaves the field** | Nothing | One line, "Something at the field needs you", and the phone's push token. No names |
| **What you need from Apple** | Its yes to a request for your app's id | A push key of your developer account |
| **In the app's build** | `local` set to true in `app/app.json`, under `extra.push` | `apple` set to true in the same place |
| **On the field's computer** | The name of the field's Wi-Fi, on **Setup → Notices on phones** | The push key, on the same page |
| **On each phone** | **More → Notices → Notices on this phone**, then **Tell me while this phone is locked** | The same switch |

Setting `local` to true before Apple has agreed makes the build fail. If you build the app under a name of your own, the way through Apple
also needs your app's id in place of ours in [`push/push.go`](https://github.com/Galaxia5987/galaxia-fms/blob/main/push/push.go), and the FMS built from that.

> [!NOTE]
> **Neither way has run with Apple or on a real iPhone yet.** Tell us how it went:
> [the project's issues](https://github.com/Galaxia5987/galaxia-fms/issues).

[Being told on a locked phone](../notices.md#being-told-on-a-locked-phone) has every detail of what is sent and kept.

## If it does not work

- **There is no switch on "Notices on this phone".** This build of the app has neither way in it.
- **"This field is not set up to tell a locked phone."** Do the field's part on **Setup → Notices on phones**.
- **"The phone does not allow Galaxia to show notifications."** Press **Open the settings** and allow them.
- **There is no row "Notices" under More.** The Galaxia on the field's computer is older than 1.4.0.

## Where next

[Everything the app can do](everything.md), or [Notices](../notices.md) for the list on the FMS's pages.
