---
title: Every screen and its address
description: "The displays of Galaxia FMS for the audience, the drive teams, the pits, the announcer and the field staff, and the address of each."
---

# Every screen and its address

Which screens Galaxia has, what each one is for, and how to open it on a TV, a tablet or a laptop. This page is for whoever sets up the room. You need
a screen with a web browser on the field's network. Nothing is installed on it, and **only the team E-stop screen and the panels ask for a sign-in**,
once the field has accounts.

> [!NOTE]
> **Tried in a computer's browser only**, not on a real TV. Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>.

## Open a screen

1. On the field computer open **Displays → On a TV or phone (QR codes)**.
2. Connect the TV, tablet or phone to the field's network.
3. Scan the code of the screen you want, or type its address. Every address below comes after `http://<field computer>:8080`, which is
   `http://10.0.100.5:8080` on a field with the usual addresses.
4. Make the browser full screen, usually with F11, and switch off the screen's sleep.

**Set a TV up once:** open `/display` on it. It shows a large number. From then on you choose what it shows
[from the field computer](#change-a-screen-from-the-field-computer).

## For the audience

![The audience screen in the countdown with a large 3, and the same screen in autonomous with the score bar](../images/run/audience.jpg)

| Screen | Address | Shows |
|---|---|---|
| Audience, on a TV or projector | `/displays/audience?background=%23000` | The countdown, the clock, the live score and the result, on black. It plays the match sounds |
| Audience, over a video | `/displays/audience` | The same on green, for a [stream](../live-stream.md) |
| Wall | `/displays/wall` | The score bar at the top, for a second screen beside the audience's |
| Standings | `/displays/rankings` | The rankings, scrolling |
| Bracket | `/displays/bracket` | The playoff bracket |
| Logo | `/displays/logo` | A logo and a line of your own |

What the audience screen shows is chosen on **Match play**, under **Audience display**. It changes by itself when a match starts. Black before a match
is right: choose **Match intro** or press **Show overlay** to show something.

## For the drive teams

![Two screens over driver stations: team 1234 is ready and waits for the field, team 9996 is told to connect its driver station](../images/run/alliance-station.jpg)

| Screen | Address | Shows |
|---|---|---|
| Alliance station | `/displays/alliance_station?station=R1` | Before a match the team and what it still has to do, then the clock and the score |
| Team E-stop | `/displays/team_estop?station=R1` | Two buttons that stop this station's robot. See [Stopping a robot](stops.md#the-team-e-stop-screen) |

`R1` to `R3` are red, `B1` to `B3` blue. For screens between the stations, `N1` is the blue score, `N2` the clock and `N3` the red score.

## For the pits

![The queueing screen: the match on the field, and beside it the team waiting to play with a code to scan](../images/run/queueing.jpg)

| Screen | Address | Shows |
|---|---|---|
| Queueing | `/displays/queueing` | The next matches, and for the [practice queue](../practice-queue.md) who waits and the code to join |
| Join the line, on a phone | `/queue` | The form for a team to get in line |

Open the queueing screen with the address that the phones use, not with `localhost`: its code points to the address it was opened with.

## For the announcer

`/displays/announcer` has the teams of the match with name, school, town and rank, the clock, the score, and the result when it is posted.
**More** beside a team shows what else is in the team list. A team without these in **Setup → Team list** shows only its number.

![The announcer's screen with two red and two blue teams, the clock and the score](../images/run/announcer.jpg)

## For the field staff

![The field monitor: four teams connected, in green, with their battery voltage, and two empty stations](../images/run/field-monitor.jpg)

| Screen | Address | Shows |
|---|---|---|
| Field monitor | `/displays/field_monitor` | Each station's driver station, radio, robot and battery |
| Field monitor for the technician (FTA) | `/displays/field_monitor?fta=true` | The same, with notes about each team and how the event keeps its times |
| Driver stations of one side | `/displays/field_monitor?ds=true&reversed=false` | One alliance, for a screen behind its drivers: red, or blue with `reversed=true` |
| FMS field monitor | `/displays/fms_field_monitor` | The same in the style of the official field monitor |
| Unpicked teams | `/displays/unpicked?inverted=true` | Who is still free in alliance selection |

## For the room, without a match

| Screen | Address | Shows |
|---|---|---|
| Workshop | `/displays/workshop` | The robot, its battery and code, and the practice clock. See [The workshop screen](../workshop-screen.md) |
| Big clock | `/practice/clock` | The clock of driver practice, large, for the driver. See [Drills](drills.md) |
| Web page | `/displays/webpage?url=https://example.org` | Any page that allows to be shown inside another |
| Twitch, YouTube | `/displays/twitch?channel=<channel>`, `/displays/youtube?videoId=<id>` | A live stream. Needs internet |

## Panels, for referees and scorers

These change the match, so they ask for a sign-in once the field has accounts.

| Panel | Address |
|---|---|
| Head referee | `/panels/referee` |
| Line referee, one on each phone | `/panels/referee?hr=false` |
| Scoring | **Panels** in the menu lists one for each position of your game |

## Change a screen from the field computer

**Setup → Displays** lists every screen that is open, under **Connected Displays**.

1. Find it by its **ID**. A screen opened at `/display` shows that number.
2. Give it a **Nickname**, such as "TV in the pits". Without one, a screen that is switched off leaves the list after half an hour.
3. Choose its **Type**, and if needed its **Configuration**: the options from the address, joined with `&`.
4. Press the tick. The screen changes within a second or two.

| Option | For | Does |
|---|---|---|
| `sound=false` | Audience | No sound. For all but one, when several are in a room |
| `reversed=true` | Audience, wall, field monitor | Swaps the sides, for a screen on the other side of the field |
| `zoomFactor=1.5` | Audience, wall | Larger |
| `overlayLocation=top` | Audience | The score bar at the top |
| `message=Welcome` | Logo, wall | A line of your own |

## If it does not work

- **The page does not open.** The screen is on another network. Try `http://10.0.100.5:8080` on it.
- **It stays black.** For the audience screen see [above](#for-the-audience).
- **It shows something old.** **Force Reload of All Displays** on **Setup → Displays** loads all of them again.
- **No sound.** Some browsers play sound only after somebody has clicked on the page once.

## Next

[Before the start](before-the-start.md) says what the screens over the driver stations wait for.
