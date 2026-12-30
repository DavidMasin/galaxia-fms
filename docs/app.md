# The iPhone app

Galaxia FMS on an iPhone or iPad: watch and run matches, score, referee, see the field's devices, change its mode, and
manage who may do what. It is in `app/` (Expo and React Native). It has no server of its own: it talks only to the
field's computer, and each field has its own [accounts](accounts.md).

It runs on Android phones too: [app-android.md](app-android.md) says how they get it and what is different.

![The app during a match](images/app-phone.png)

## Connecting to a field

1. Put the phone on the field's Wi-Fi. When iOS asks whether Galaxia may find devices on the local network, allow it.
1. Scan the code on Setup → Accounts of the FMS, or type the address of the field's computer (usually `10.0.100.5:8080`).
   With the code the phone knows the field for certain. After typing, compare the check code on the screen with the one
   beside the code on Setup → Accounts.
   A field that is on the same Wi-Fi is mostly in the list by itself after a few seconds. One the phone knows says **on this
   Wi-Fi now**, also when its computer has another address.
1. The first person makes the field's admin account, with the setup code shown on the field's own computer. Everybody
   else joins with an invitation, or asks for an account. Then the app opens on the screen of their role.

**Without a field**, press **Look around without a field** on the first screen. Everything there is made up and nothing is sent. The
stop there stops nothing. **Leave** is above it.

The app remembers several fields. A field is known by its id, not by its address: if another field answers at an address,
the app says so and sends it nothing of the first one's account. It asks for the id before the first request and after each
break in the connection. A phone that knows more than one field shows the name and
colour of the one it is on above the stop.

When nothing answers, the app says why as far as the phone can tell, and goes on trying, so nothing has to be pressed
again once it is put right:

| The app says | What to do |
|---|---|
| The phone is on no Wi-Fi | Join the field's Wi-Fi. |
| Galaxia may not use the local network | Press Open Settings and turn on Local Network. iOS asks only once. |
| A VPN is on | Turn it off, or let it leave the field's network alone. |
| The phone may be on another Wi-Fi | Join the field's. The phone's own address there begins like the field's. |
| The Galaxia there is too old | Update it on the field's computer. The app needs one from 2026-12-27 or later. |
| Is Galaxia running? | Look at the field's computer: Galaxia has to be open, and Windows must let it answer on private networks. |

## The stop

The red bar is on every screen while an account may stop robots. The first tap opens the stop sheet, the second one stops:
the match, or one robot (E-stop, or A-stop for the autonomous period). A team account sees only its own robot.

- It says "Stopped" only when the field's computer has answered that it is so. Without an answer it sends the stop
  again every two seconds, four times in all, and leaves the earlier ones open, as on a bad Wi-Fi a connection alone can
  take longer. After two seconds it says that there is no answer yet and to use the stop button at the field, and after 9
  seconds it fills the screen with NOT STOPPED.
- After two seconds without a word from the field, the bar says that the field does not hear the phone.
- **It is a second stop, never the only one.** It needs Wi-Fi. Somebody has to stand at the stop button of the field.
- Nothing in the open sheet moves: what it has to say stands in the place of its title, so no button slips away from
  under a finger. NOT STOPPED stays until the field confirms a stop or somebody closes it.
- Once the autonomous period is over, a robot is always E-stopped, as the field refuses an A-stop then.
- With the driver stations in control, Galaxia's stops reach no robot, and the app says that too: NOT STOPPED then names
  the space bar of the driver station instead of the field's button, and offers no second try.

Starting a match takes a hold of one second. Committing, discarding and changing the field's mode ask first or are held.

If the app makes a mistake in one screen, that screen says so and offers to try again. The stop bar and the other tabs
go on working.

## For the programming team

**More → Programming** is there when the field's Galaxia has at least one of these, and shows those it has. They need no
match and no schedule. When the field is used for programming or practice it is a tab of its own, and for programming the
app opens there.

| Screen | What it is for | Who sees it |
|---|---|---|
| The first one | The robot as it says itself: enabled or not, battery, alerts, limits, code version, what the code printed. Mark a moment in the recording, record while disabled, and say who has the robot | accounts that may reach the robot |
| Values | Any value of the robot by a part of its name, and up to 4 of them as charts of the last 30 seconds | the same |
| Recordings | What the field recorded each time the robot was enabled: alerts, limits, marks, charts, a name, a note and how it went | the same |
| New computers | Letting a computer in that wants to put code on the robot | accounts with "Let computers in to the robot" |
| Devices without a match | Sensors live, lamps, displays and sounds to try, stopwatches between two sensors, sharing with the robot | everybody; changing needs "Add and test field devices" or "Put code on the robot" |

The side screen beside the laptop, comparing two recordings, checking the robot, its code and its batteries are in
[The robot on the phone](robot-on-the-phone.md).

- What the robot said more than two seconds ago is shown as "Not known". No state of the robot is ever green: a disabled
  robot can be enabled by its driver at any moment.
- When a computer begins to wait, the app says so on every screen to those who may let one in. The alert only opens the
  screen. **Compare the code there with the one on the computer's own screen** before you let it in: its name and address
  say nothing about whose it is. Without a code there is no button.
  A driver station that wants the robot too is let in there as well, and **Who can reach what** leads there.
- A chart holds each value until the robot says another one, and ends where the robot was last heard.
- An output that was switched on goes off by itself soon after the screen is closed. Parts that move are not there.
  A relay, a plain output or a servo output could drive a motor, so it has no switch until somebody who may set up devices says that nothing
  on it moves.
- While the driver stations are in control, the screen and the stop bar say that only the robot's own driver station stops it.

## A driver's practice

[Coaching from the phone](app-practice.md) has the drills, the notes and the stopwatch that needs no field.

With a Galaxia that knows what the field is used for, the tabs follow it. For programming and practice they are Field,
Practice, Score and More, and the tournament is a row on Field and in More. For an event they are as before, and so they are
with an older Galaxia.

1. Choose the robot once, under **Robots of the practice**. No schedule and no committing is needed.
1. Choose who drives and what: a whole match, a part of it, or free driving with a clock. The field remembers it.
1. Hold **Start** for a second. The clock counts down, and the phone shakes at each change and in the last three seconds.
1. Tap **Scored** each time the robot scores. The app shows how long the last cycle took and the average.
1. After the run it shows the score, the lowest battery and the time without a connection. Hold **Start again** for the
   next one: nothing starts by itself.

**Practice runs** lists the runs and what each driver did: best score, fastest and average cycle. A run can be given to the
right driver, get a note, or be removed.

While the driver stations enable their robots themselves, as in the field's normal mode, a run is only a clock and a line
in that list. The button then says **Start the clock**, and the page and the stop bar say that a robot is stopped on its
driver station. When the field is not heard, the clock stands still and says so. The phone plays no sounds.

## What the app does

| Function | In the app |
|---|---|
| Clock, score, phase, what is missing before a match | yes |
| Station, robot, radio and battery state, why a robot is not ready | yes |
| Load, start and stop a match, bypass, change teams, test match | yes |
| E-stop, A-stop, release of an A-stop before a match | yes |
| Practice match: type the teams, and it is on the field | yes; a test match, so its score is not kept |
| Commit or discard, let volunteers or teams enter | yes |
| Timeout | yes |
| Alerts while the app is open: a robot lost its link in a match, a device failed, your team is next in the queue | yes; none while the phone is locked |
| The list of what needs somebody ([Notices](notices.md)) | yes, under More, with a Galaxia that has it. A closed or locked phone may tell nothing |
| Audience and station displays | yes, choosing what they show |
| Scoring panels of any game, undo, "my score is right" | yes, made from the game's definition |
| Head referee and line referee: fouls, rules, cards | yes |
| Schedule, results, rankings, alliances | yes |
| Correcting a result | yes, for a match of the game that is set now; an older game on the FMS's page |
| Bracket, alliance selection | the FMS's page, opened signed in |
| Teams: add, change, remove | yes |
| Practice queue, making a match of it | yes |
| Field devices: health, what to do about it, approve, name, identify, restart | yes |
| Adding a ready-made device, choosing what each button, sensor and light does, trying them all by hand | yes; putting the program on a new board needs a computer |
| Moving parts of the field: keep still, let them move | yes, letting them move asks first |
| Automations: how they stand, on and off, run once, pause all, outputs off, field checks and ignoring one | yes; running one, ignoring a check and letting outputs work ask first |
| Changing automations, moving a part by holding a button | the FMS's page |
| The robot's values, recordings, marking a moment, who has the robot | yes, with a Galaxia that has them; the settings, removing a recording and its log files on the FMS's page |
| Letting a new computer in to the robot, taking one off | yes, with a Galaxia that has it |
| Field devices without a match: live sensors, lamps, stopwatches | yes, with a Galaxia that has it |
| Cameras: state of the camera program, a new picture every second | view only; the pictures for admins and field technicians |
| The field's radio, switch, routers and switch ports: how they have been | view only, through the field app |
| Field mode (FMS, driver stations in control, normal), its steps | yes, through the field app |
| Practice timer | yes, through the field app |
| Robot logs: battery and connection through a match, test matches included | yes, of today and yesterday, and of each match; older test matches on the FMS's page |
| Who can reach what: people, computers and phones, for how long, letting a waiting computer or driver station in | yes, with a Galaxia that answers `/api/v1/access`; hidden with an older one |
| Accounts, single permissions for one account, invitations, approvals, activity log, own password and devices | yes |
| Who is signed in where, signing somebody out on a lost phone | yes |
| Saving a backup of the database on the field's computer | yes |
| Event settings, games, making a schedule, breaks, displays, lower thirds, sponsors, awards, judging, lights, OBS, webhooks | the FMS's pages |
| Radio firmware, changing switch ports, network map, share, profile of the field app | not in the app: on the field's computer |
| Printing, taking a backup away, restoring the database | not in the app: on the field's computer |
| Driver station app: windows, layouts, driving | not in the app: it belongs on the driver station |
| The cameras' films: which there are, how they stand with DogLog, opening a run in DogLog Studio, marking a moment while the robot is enabled | yes, with a field that records its cameras; no film plays in the app |
| Live camera video, the live stream | not in the app |

A role sees only what it may do. The field checks each request itself; what the app hides is only a courtesy.

## What is kept on the phone

The fields it knows and one token for each, in the keychain, for that phone only. Never a password. Signing out removes
the token on the phone and on the field.

Between the phone and the field everything is encrypted, and the app accepts only the field's own certificate
([accounts.md](accounts.md#encrypted-sign-in)). iOS and React Native would refuse a certificate that no authority vouches for,
so `modules/field-link` makes the connections: a small native module that compares the certificate with the one from the
code. The app never falls back to plain HTTP with a password or token. It uses plain HTTP only to ask an address without
HTTPS what is there, to tell a Galaxia that is too old for the app from a field that does not answer.

`modules/field-link` speaks HTTP over iOS's Network.framework itself. `URLSession`, the usual way, asks iOS's certificate
service about every new connection, and while that service updates its lists (seen for minutes on new simulators) nothing
gets through, stops included. The FMS's own pages in the app still go through that service.

The app keeps no cache of what it loads, as iOS would write the token beside it (`app/plugins/with-no-url-cache.js`),
and the FMS's pages open without keeping their sign-in on the phone.
Another field that got the address sees no request, as the phone checks the certificate before it sends anything. In a
browser, without HTTPS, the app asks who is at the address before a request with the token, unless the live connection to
the field has been heard in the last second, and ends the requests that are on their way at a break.

## Working on it

```
cd app
npm ci
npx expo start        # a development build or a simulator; `w` opens it in a browser
npx tsc --noEmit && npx eslint . && npx jest
```

`modules/field-link/test/run.sh` tries the native half of the HTTPS on a Mac. In a browser the app uses plain HTTP.

Start an FMS to try it against with `./galaxia-fms -dev -no-window -port 8080`, and a pretend field app with
`go run ./cmd/galaxia-field -simulate -no-window`.

- `src/api` is the client and the messages, `src/store` the session, the live connection and the stop sheet, `src/lib`
  the rules without a screen, `src/components` what screens are made of, and `src/app` the screens by address.
- All words are in `src/strings.ts`, all colours in `src/theme/colors.ts`. Nothing names a game: controls come from the
  game's definition.
- `e2e-ids.md` lists what a test on a simulator can press. Add to it with a new control.
- What the FMS adds for the app is in `web/api_app.go`: the live connection `/api/v1/app/live`, `/api/v1/stop`,
  `/api/v1/match/{command}` and the team list. [openapi.yaml](openapi.yaml) describes them.

## TestFlight

The Expo project is `@davidmasin/galaxia-fms`, on the same Apple team as FRCBOM, with the bundle id
`com.frcbom.galaxiafms`. Certificates and the App Store Connect key are kept by Expo, not here.

```
cd app
npx eas-cli build --platform ios --profile production --auto-submit
```

The build number goes up by itself. Raise `version` in `app.json` for a new version. This only sends to TestFlight;
nothing is released in the App Store.
