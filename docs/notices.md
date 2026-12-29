# Notices: what somebody at the field should know now

Galaxia keeps one list of what needs a person: a computer that waits to be let in, a robot that is not heard any more, a low
battery, a field device that stopped answering. The bell on every FMS page shows it, and so does **More → Notices** in the
iPhone app. A notice only tells. It stops nothing, enables nothing and lets nobody in, and none coming does not mean that all
is well.

![The bell's list on an FMS page](images/notices/bell.png)

![More, the notices light and dark, and a new one over the stop bar](images/notices/app.png)

## Reading them

- The number at the bell counts what is new to you and needs somebody. What you looked at on one screen is seen on the others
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
| Access ends soon | 10 minutes before | That person, and those who may let in |
| The disk is nearly full, or Galaxia Field stopped | At once, or after 20 seconds | Those who set up the field |

What the robot says of itself can be written by anything that reaches it. It makes a notice, and is trusted for nothing else.

## On the phone

- **The app is open:** it tells at once. This needs no switch.
- **The app is closed or the phone is locked:** do not count on it. **Notices on this phone** in More → Notices lets the phone look
  by itself, and iOS decides when: often hours apart, more likely at night on the charger, never after the app was swiped away.
  On a locked iPhone the look finds nothing, because the sign-in is kept where only an unlocked phone can read it.

The phone asks for its permission when the switch is pressed, and not before. The lock screen says what kind of thing it is and
since when, and names nobody. What is older than half an hour is not told there. The number on the icon is from the last time
the phone looked. No push token is asked for, and nothing goes through Apple, Google or Expo.

## Being told on a locked phone: two ways, neither is switched on

A phone only hears of something at once if Apple lets it. Both ways need a decision by whoever owns the app and the field.

### 1. Local push over the field's own Wi-Fi

Apple's [Local Push Connectivity](https://developer.apple.com/documentation/networkextension/local-push-connectivity) keeps a small
part of the app connected to a computer on chosen Wi-Fi networks, also on a locked phone. No internet and no outside service.

- **What leaves the field:** nothing.
- **What it takes:** Apple has to allow it for the app, which is
  [asked for on a form](https://developer.apple.com/contact/request/local-push-connectivity). Then a second program inside the app in
  Swift, which listens to `/api/v1/notices/ws` with the field's own certificate, a token of its own that may only read notices,
  and the name of the field's Wi-Fi in the app.
- **What it cannot do:** tell anybody who is not on the field's Wi-Fi.

### 2. Push through Apple

The field's computer sends each notice to Apple, and Apple to the phone.

- **What would leave the field, for each notice and phone:** the phone's push token, the app's name, one fixed line,
  "Something at the field needs you", and the time. Not which field, who, which computer, which robot or what happened: the app
  reads that from the field's computer once it is opened. Apple also sees the internet address that the field sends from.
- **What it takes:** internet at the field's computer, which a field often has not, a push key of the Apple account, and
  a place for that key. It must not be in Galaxia's installer, where everybody could read it: it would be on one field's
  computer, put there by hand, or with a service such as Expo's, which then sees the same as Apple.
- **What the field would keep:** the push token of each phone, on its account, deleted with the sign-out.
- **What it cannot do:** promise that it arrives, or when.

The first fits a field without internet and tells nobody outside anything, so it is the one to ask for first.

## For programs

`GET /api/v1/notices`, `POST /api/v1/notices/seen` and `GET /api/v1/notices/ws` are in [openapi.yaml](openapi.yaml). Each caller gets
what its permissions allow. Another part of Galaxia tells something with `arena.Notices.Raise` and ends it with
`arena.Notices.Clear`, under the same key. Both may be called as often as wanted. A text holds no code, token or password.
