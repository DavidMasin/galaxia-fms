---
title: Notices
description: "What the bell in Galaxia FMS and the notices in the phone app tell you, who is told what, and how to be told on a locked phone."
---

# Notices: what somebody at the field should know now

How Galaxia tells people that something needs them, on a computer and on a phone. This page is for everybody who looks after the field. The last
part, about locked phones, is for whoever builds the app.

> [!NOTE]
> **Tried in simulation only. Nothing was ever sent to a real locked phone.** Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>.

Galaxia keeps one list of what needs a person: a computer that waits to be let in, a robot that is not heard any more, a low
battery, a field device that stopped answering. The bell on every FMS page shows it, and so does **More → Notices** in the
iPhone app. A notice only tells. It stops nothing, enables nothing and lets nobody in, and none coming does not mean that all
is well.

![The bell's list on an FMS page](images/notices/bell.png)

![More, the notices light and dark, and a new one over the stop bar](images/notices/app.png)

## Reading them

- The number at the bell counts what is new to you, still so and needs somebody. What you looked at on one screen is seen on the others
  too, if you are signed in there as the same person.
- A new one also shows for 12 seconds in a corner of the page, or over the stop bar in the app. It moves no button.
- A press opens the screen that shows the thing. What to do about it is done there.
- "Over since 17:04" means that it is no longer so. Notices are kept for 18 hours, also over a restart.

| What | When | Who is told |
|---|---|---|
| A computer asks to be let in | At once, until somebody answered it | Those who may let it in |
| The robot is not heard any more | 20 seconds after its last word | Those who may see the robot |
| The robot's battery is low | Under 11.9 V for 30 seconds while it is disabled, or under 8.5 V for 5 seconds while it drives | The same |
| The robot's program says an error, or a limit of the Robot page is passed | At once | The same |
| A field device does not answer, or holds a stop | After 20 seconds, or at once | Those who look after devices or run matches |
| A camera is black, frozen or gone, a film is not written or not whole, or the camera program stopped ([the recording light](recording-light.md)) | After 5 to 15 seconds, while the field is in use | Those who may see the robot, look after devices or run matches |
| Access ends soon | 10 minutes before | That person, and those who may let in |
| The disk is nearly full, or Galaxia Field stopped | At once, or after 20 seconds | Those who set up the field |

What the robot says of itself can be written by anything that reaches it. It makes a notice, and is trusted for nothing else.

## On the phone

- **The app is open:** it tells at once, over the stop bar. It can cover the lowest part of a screen for those 12 seconds.
- **The app is closed or the phone is locked:** nothing, unless one of the [two ways](#being-told-on-a-locked-phone) below is set up.
  **Notices on this phone** in More → Notices says how it is on that phone.

The app does not look at the field by itself while it is closed. iOS would let it only hours apart, and on a locked phone the app
finds neither its sign-in nor its fields, which are kept where only an unlocked phone can read them.

## Being told on a locked phone

A phone only hears of something at once if Apple lets it. There are two ways. Each works without the other, both are off until
somebody sets them up, and each needs its part in the build of the app. **Setup → Notices on phones** sets up the field's side,
and **Notices on this phone** in the app says which of them work on that phone. The switch there is for both. The phone asks for
its permission when it is pressed, and not before.

![The page Notices on phones, with the name of the field's Wi-Fi on the left and the key from Apple on the right](images/notices/locked.png)

### Over the field's own Wi-Fi

Put the name of the field's Wi-Fi in. On that network iOS keeps a small part of the app running, also while the phone is locked
([Local Push Connectivity](https://developer.apple.com/documentation/networkextension/local-push-connectivity)). It listens to
the field's computer, checks its certificate as the app does, and shows what kind of thing it is and since when, and names
nobody. What is over or older than half an hour is not told. It needs no internet.

- **What leaves the field:** nothing.
- **What it may do:** its token opens `/api/v1/notices/ws` and nothing else, and ends with the sign-in on that phone.
- **What it cannot do:** tell anybody who is not on the field's Wi-Fi.

### Through Apple

Put the push key of the Apple account in, on the field's computer itself. The field then asks Apple to show one line on a phone,
"Something at the field needs you". It does so only if the notice is still so after 8 seconds, the app is not open, the person has
not seen it elsewhere and the phone did not hear it over the Wi-Fi. A phone gets at most one such line a minute.

- **What leaves the field, for each line and phone:** the phone's push token, the app's id, the line, when it is too old to
  show, and a signature made with the key, which names the key and the Apple account. Not which field, who, which computer,
  which robot or what happened: the app reads that from the field's computer once it is opened. Apple also sees the internet
  address that the field sends from. It all goes to `api.push.apple.com` and nowhere else.
- **What the field keeps:** the key, in `phones.json` beside the database, a file that only the account that runs Galaxia can read on
  Linux and a Mac. On Windows it is as safe as the folder of the database. It is in no backup, and no page or answer shows it
  again. And the push token of each phone, with its sign-in, deleted with the sign-out, the switch in the app or the key.
- **Without internet** it is tried again for 10 minutes, and the page says that it did not work. Nothing else waits for it.
- **What it cannot do:** promise that it arrives, or when.

**Remove the key** ends it at once. A key that got into other hands is taken back at Apple, under Keys of the developer account.

### The app's part

Apple refuses a build with something that it has not allowed yet, so both are off in `extra.push` of `app/app.json`:

| | Before it is set to true | What it adds |
|---|---|---|
| `apple` | Nothing: Expo switches Push Notifications on for the app's id with the next build | The right to a push token |
| `local` | Apple's yes to [the form](https://developer.apple.com/contact/request/local-push-connectivity) for the app's id | The extension in `app/local-push/`, and its token in a keychain group that the two share |

Then it takes a new build. An app without a part, or a field that is not set up for it, changes nothing for the other. The build
of the extension is tried on a Mac by `.github/workflows/test.yml`; whether iOS starts it is only seen on an iPhone, with Apple's yes.

## Next

- [The phone app](app.md): put it on a phone and connect it to the field.
- [Before the start](run/before-the-start.md): what holds up a match.

## For programs

`GET /api/v1/notices`, `POST /api/v1/notices/seen` and `GET /api/v1/notices/ws` are in [openapi.yaml](openapi.yaml), and so is `/api/v1/notices/phone`, with
which the app sets a phone up. Each caller gets
what its permissions allow. Another part of Galaxia tells something with `arena.Notices.Raise` and ends it with
`arena.Notices.Clear`, under the same key. A notice without `For` and `Users` is shown to nobody. Both may be called as often as wanted. A text holds no code, token or password.
