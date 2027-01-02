---
title: Everything the app can do
description: The Galaxia phone app in full - the red Stop bar and what it says, a table of what is in the app and what is not, and what is kept on the phone.
---

# Everything the app can do

The reference of the Galaxia app for iPhone, iPad and [Android](../app-android.md): how its stop behaves, what it can do and what it leaves to
the field computer, and what it keeps on your phone. New to the app? Begin with [The phone app](../app.md).

> [!NOTE]
> **Tried on simulators only**, with a simulated field and robot. This has not been tried on a real phone at a real field yet. Tell us how it
> went: [the project's issues](https://github.com/Galaxia5987/galaxia-fms/issues).

![Two phone screens of the demo field. A scoring panel for the red alliance, made from the game's definition. The head referee's screen with the buttons for fouls and the cards](../images/app/score-and-referee.jpg)

| You want to | Read |
|---|---|
| Put the app on a phone | [Get the app](get.md) |
| Connect it to your field, or look around without one | [Connect to a field](connect.md) |
| Coach driver practice | [Coaching from the phone](../app-practice.md) |
| Work on the robot's code | [The robot on the phone](../robot-on-the-phone.md) |
| Know when the phone tells you something | [Notices on the phone](notices.md) |
| Change or build the app | [Build and test the app](build.md) |

On an iPad the tabs stand at the side:

![The app on an iPad: the tabs at the left, the demo field's match clock, and the stations with one robot enabled](../images/app/ipad.jpg)

## The stop

> [!WARNING]
> **It is a second stop, never the only one.** It needs the Wi-Fi and the field computer. Keep the Driver Station's own stop and the
> robot's main breaker within reach, and somebody at the stop button of the field. What each stop does, in every mode, is in
> [Stopping a robot](../run/stops.md).

![Two phone screens. The stop sheet of the demo field: the large button Stop the match, and a button for each robot. The stopwatch: a clock that says it is only a clock](../images/app/stop-and-stopwatch.jpg)

The red bar is on every screen while an account may stop robots. The first tap opens the stop sheet, the second one stops:
the match, or one robot (E-stop, or A-stop for the autonomous period). A team account sees only its own robot.

- It says "Stopped" only when the field computer has answered that it is so. Without an answer it sends the stop
    again every two seconds, four times in all, and leaves the earlier ones open, as on a bad Wi-Fi a connection alone can
    take longer. After two seconds it says that there is no answer yet and to use the stop button at the field, and after 9
    seconds it fills the screen with NOT STOPPED.
- After two seconds without a word from the field, the bar says that the field does not hear the phone.
- Nothing in the open sheet moves: what it has to say stands in the place of its title, so no button slips away from
    under a finger. NOT STOPPED stays until the field confirms a stop or somebody closes it.
- Once the autonomous period is over, a robot is always E-stopped, as the field refuses an A-stop then.
- In the field's normal mode, and with the driver stations in control, Galaxia's stops reach no robot, and the app says that too: NOT STOPPED then names
    the space bar of the robot's driver station instead of the field's button, and offers no second try.

Starting a match takes a hold of one second. Committing, discarding and changing the field's mode ask first or are held.

If the app makes a mistake in one screen, that screen says so and offers to try again. The stop bar and the other tabs
go on working.

## What the app does

"The FMS's page" means that the app opens that page of the field computer, signed in as you.

| Function | In the app |
|---|---|
| Clock, score, phase, what is missing before a match | yes |
| Station, robot, radio and battery state, why a robot is not ready | yes |
| Load, start and stop a match, bypass, change teams, test match | yes |
| E-stop, A-stop, release of an A-stop before a match | yes |
| Practice match: type the teams, and it is on the field | yes; a test match, so its score is not kept |
| Driver practice: the clock, counting, drills, notes, each driver's progress | yes; see [Coaching from the phone](../app-practice.md) for who may run it |
| A stopwatch for practice without a field | yes, on the phone alone |
| Commit or discard, let volunteers or teams enter | yes |
| Timeout | yes |
| Alerts while the app is open: a robot lost its link in a match, a device failed, your team is next in the queue | yes; none while the phone is locked |
| The list of what needs somebody ([Notices](../notices.md)) | yes, under More, with Galaxia 1.4.0 or newer. [A closed or locked phone tells nothing](notices.md#while-the-phone-is-locked) |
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
| Saving a backup of the database on the field computer | yes |
| Event settings, games, making a schedule, breaks, displays, lower thirds, sponsors, awards, judging, lights, OBS, webhooks | the FMS's pages |
| Radio firmware, changing switch ports, network map, share, profile of the field app | not in the app: on the field computer |
| Printing, taking a backup away, restoring the database | not in the app: on the field computer |
| Driver station app: windows, layouts, driving | not in the app: it belongs on the driver station |
| The cameras' films: which there are, how they stand with DogLog, opening a run in DogLog Studio, marking a moment while the robot is enabled | yes, with a field that records its cameras; no film plays in the app |
| Live camera video, the live stream | not in the app |

A role sees only what it may do. The field checks each request itself; what the app hides is only a courtesy.

## What is kept on the phone

The fields it knows and one token for each, in the keychain, for that phone only. Never a password. Signing out removes
the token on the phone and on the field.

Between the phone and the field everything is encrypted, and the app accepts only the field's own certificate
([accounts.md](../accounts.md#encrypted-sign-in)). iOS and React Native would refuse a certificate that no authority vouches for,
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

## If it does not work

- **Nothing answers:** [what the app says, and what to do](connect.md#if-it-does-not-work).
- **A screen or a row is missing.** Your account may not use it, or the Galaxia on the field computer is older than the app.
- **This screen does not work.** The app made a mistake there. The stop bar and the other screens go on working. Press **Try again**, and
    [tell us](https://github.com/Galaxia5987/galaxia-fms/issues) what it says.

## Where next

[Accounts](../accounts.md): what each role may do, and how to sign a lost phone out.
