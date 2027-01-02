---
title: The team E-stop display
description: Report on the touch screen at each station with which a team stops its own robot.
search:
  boost: 0.5
---

# The team E-stop display

Finished 2026-12-01. Ported from Cheesy Arena pull request
[#321](https://github.com/Team254/cheesy-arena/pull/321) (open upstream when this was written) and adapted to how
Galaxia works. Two sessions ported it at the same time; the port on `main` is commit `2d0148b`, and a second commit
added what the other port had and it lacked (listed below). How it works is in
[docs/architecture.md](../architecture.md#match-state-machine-m3b).

## What works

- **A touch screen at each station** (`/displays/team_estop?station=R1` to `B3`, in the Display menu under Team
      E-Stop, and a display type of its own on Setup → Displays). It shows the team number on a bar in the colour of
      its alliance, the match clock, the station and the phase that is running, and two large buttons, E-STOP and
      A-STOP, that stop that station's robot and no other.
- **E-STOP** works during the countdown and the match, and stays until the match is over. During the countdown it
      calls the start off, as every team E-stop does.
- **A-STOP** before the match (or during a timeout or the countdown) makes the robot sit out autonomous without
      keeping the match from starting; the team can take it back until the match starts. It is also held through a
      phase that a game puts before its autonomous one. Pressed during autonomous, it stops the robot until autonomous
      is over.
- **The buttons on the field always win**, the PLC's and field devices' alike. While one holds the A-stop the
      display cannot release it, and letting go of it releases the display's A-stop too.
- **Only a referee's or an admin's login makes the buttons work**, or anyone's while logins are off. The display
      itself opens without one and shows NOT LOGGED IN with a link to log in. The login is checked for every press and
      once a second, so a session that ends shows at once.
- **A login made from the display lasts 16 hours**, through browser restarts, and is then refused by the server.
      Other logins are unchanged.
- **Every press is recorded**, carried out or refused: a line in the log with the display, its nickname, address
      and station, and a `station.stop_command` event with the login too, which the journal keeps for 30 days and
      webhooks can subscribe to.
- **A display set up for something that is not a station** still opens, says so, and refuses every press.

## How to use it

1. Open Display → Team E-Stop → the station on the screen at that station (or set an existing display to Team
     E-Stop on Setup → Displays).
2. If logins are on, tap the NOT LOGGED IN banner and log in as a referee or admin. The display stays logged in
     until the next morning.
3. During a match the team taps E-STOP; before the match, A-STOP. Tapping A-STOPPED again before the match starts
     takes it back.

## What was adapted from the pull request, and why

| Upstream | Galaxia | Why |
|----------|---------|-----|
| The 2026 game's hub shift timer and auto winner | The match clock, the station and the current phase, from the game view | No game may be named in the code |
| `stopMutex` around stops and the start | The arena's lock | It already orders every stop against the loop pass that starts the match |
| `StartMatch`, the transitional state | `Countdown` | An E-stop during the countdown calls the start off, as a team E-stop button does here |
| A-stop held through `AutoPeriod` | Held until the first stretch of autonomous phases is over, through a phase before it | A game may put a phase before autonomous |
| The PLC's button wins | The PLC's or a device's button wins | Field devices stop stations too; both reach the arena as the same level |
| Admin login | Admin or referee | The referee role runs the referee panel, the field's side of a match; a scorer's or a read-only login may not stop robots |
| Log line | Log line and a `station.stop_command` event | The log is not kept; the journal is |

## The second commit

Added on top of `2d0148b`, from the other port:

- The `station.stop_command` event (`web/team_estop_display.go`), in the webhook catalogue and the docs.
- A pre-match A-stop held through a phase that comes before the first autonomous phase, and A-stops accepted
      during one (`Arena.autonomousAhead`). Before, entering such a phase released the A-stop, so the robot would have
      run autonomous after all; that was a bug, not a choice, so the behaviour of `2d0148b` changed there.
- A test that a field device's A-stop button wins over the display, as the PLC's does. The code already treated it
      so; nothing in it changed.
- These docs: the architecture notes extended, two stale passages about stops without a PLC corrected, README,
      `docs/devices.md`, `docs/webhooks.md`, and this report.

Where the two ports differed and `2d0148b` was kept: a pre-match A-stop cannot be released during the countdown,
and a game without an autonomous phase accepts an A-stop before the match (it is released when the match starts).

## Verification

On this laptop on 2026-12-01.

**Tests.** `field/team_stops_test.go` covers both ports' rules, now with
`TestPreMatchAStopThroughAPhaseBeforeAuto` (a scratch game with a disabled phase before autonomous) and
`TestDeviceAStopButtonWins` (a virtual device bound to a station's A-stop, without a PLC).
`web/team_estop_display_test.go` adds `TestTeamEStopDisplayPublishesCommands`: a refused press and a carried-out
press each publish the event with the display, address and login, and a message that is not a stop command
publishes nothing.

**On a test copy** (port 8093, its own database, broker on 18850 and 18851, logins on), in headless Chrome at
1280×720, with both commits: NOT LOGGED IN showed, and a press sent anyway was refused with the reason on screen.
Logging in as admin from the banner came back to the display. With teams 254 and 1114 loaded, an A-stop before the
match showed "Tap to release" and was held into autonomous. E-STOP during autonomous latched. The journal held all
three presses as `station.stop_command`, the refused one with its reason and the others with the login.

**Commands.** `go build`, `go vet -composites=false -hostport=false -structtag=false ./...`,
`go run cmd/gofmt -l` (clean), `go test ./...` (24 packages pass), `game validate` and `game test`, and the race
detector on `field` and `web` (no data race).

## Limits

- The display offers "release" for a pre-match A-stop while a button also holds it; the server refuses, and the
      display shows why. It cannot tell, because whether a button holds the A-stop is not sent to it.
- Not tried on a real field: no touch screen at a station, and no PLC or device button pressed together with the
      display.
- The display shows no countdown animation and plays no sounds.
