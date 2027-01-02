Galaxia FMS [![CI](https://github.com/Galaxia5987/galaxia-fms/actions/workflows/test.yml/badge.svg)](https://github.com/Galaxia5987/galaxia-fms/actions)
===========

A field management system for an FRC practice field that can run any game from a definition file and treats
field electronics as plug-and-play devices.

**[Documentation](https://galaxia5987.github.io/galaxia-fms/)**: what Galaxia is, setting up a field, running it, and
building its electronics. It is built from [docs/](docs/); how, is in
[tools/docs-site/](tools/docs-site/README.md).

Galaxia FMS is built on [Cheesy Arena](https://github.com/Team254/cheesy-arena) by Team 254. It keeps Cheesy
Arena's match control, driver station communication, network configuration, scheduling and publishing, and
replaces the parts written for one specific game. See [NOTICE.md](NOTICE.md).

## Status

Work in progress. The design and the milestone list are in [the plan](https://galaxia5987.github.io/galaxia-fms/PLAN/); a report
for each finished milestone is in [docs/milestones/](docs/milestones/), and a running record of the work is in
[WORKLOG.md](WORKLOG.md).

Matches, scoring panels, the referee panel, match review, rankings and every display run from a game definition
file. Four example games ship in [games/](games/), two of them real FRC games. The 2025 game was written from its
game manual alone, as on a kickoff day; what that took is in
[the kickoff exercise](https://galaxia5987.github.io/galaxia-fms/milestones/kickoff-2025/).
[The game definition reference](https://galaxia5987.github.io/galaxia-fms/game-definition/) explains how to write your own.

**Practice** is the page for a driver of your own: a whole match, one part of it or free driving, without a schedule
([Driver practice](https://galaxia5987.github.io/galaxia-fms/practice/)).

**[The handbook](https://galaxia5987.github.io/galaxia-fms/handbook/)** goes from installing to an evening of matches and closing up, in simple words with
pictures. In the FMS it is under **Handbook**, also without internet.

A new field starts at Setup → Set up step by step: its name, the first account, a phone, a device, an automation and a match
without robots. See [Setting up a new field](https://galaxia5987.github.io/galaxia-fms/new-field/). For the first try on real equipment there is
[First evening](https://galaxia5987.github.io/galaxia-fms/first-try/), with an answer for each step and a report.

For a programming team, mostly without a match:
- [The Robot page](https://galaxia5987.github.io/galaxia-fms/robot-data/): a check before driving, live values, graphs, and a recording of every
  time the robot is enabled.
- [The code journal](https://galaxia5987.github.io/galaxia-fms/code-journal/): which code ran when, and the whole evening on one page.
- [Compare autonomous](https://galaxia5987.github.io/galaxia-fms/compare-autonomous/): one autonomous over the code versions, with films and values.
- [DogLog](https://galaxia5987.github.io/galaxia-fms/doglog/): each recording in DogLog Studio, its log with its films.
- [All cameras](https://galaxia5987.github.io/galaxia-fms/all-cameras/), [Log files](https://galaxia5987.github.io/galaxia-fms/log-files/): all cameras at once on one clock, and a robot's
  log file beside the films of its time.
- [Batteries](https://galaxia5987.github.io/galaxia-fms/batteries/): which battery is in, how tired each is, which to take next, and labels.
- [The field for the programmers](https://galaxia5987.github.io/galaxia-fms/programming/): the field's sensors and lights for robot code, a library for it, measurements, and a
  pretend field for at home.
- [A new computer](https://galaxia5987.github.io/galaxia-fms/joining/): a new Windows, Mac or Linux laptop reaches the robot after one yes.
- [The workshop screen](https://galaxia5987.github.io/galaxia-fms/workshop-screen/): a screen for the TV in the room.
- [Notices](https://galaxia5987.github.io/galaxia-fms/notices/): the bell, one list of what needs somebody, on every page and in the app.

Field electronics are plug-and-play:
- Sensors, buttons, E-stops, stack lights and LED strips connect over Wi-Fi (MQTT, WebSocket or HTTP) or USB.
- They are approved on Setup → Devices, bound to the match on Setup → Bindings, and lit on Setup → Lighting.
- SDKs for the ESP32, the Pico W and Python, with nine example projects, are in [sdk/](sdk/) and
  [examples/](examples/).
- [What the field does by itself](https://galaxia5987.github.io/galaxia-fms/automation/) is about lights, sounds and parts that work by themselves, and how to try them.
- [Add your first sensor](https://galaxia5987.github.io/galaxia-fms/tutorial-first-sensor/) walks through the first sensor, and
  [Field devices](https://galaxia5987.github.io/galaxia-fms/devices/) is the full reference.

Cameras around the field show the field live on one page, record every match and every time the robot is enabled, and can be streamed;
[The field cameras](https://galaxia5987.github.io/galaxia-fms/cameras/) says which program is for what and how to start. Around the films:
- [The recording light](https://galaxia5987.github.io/galaxia-fms/recording-light/): is it recording?
- [The evening strip](https://galaxia5987.github.io/galaxia-fms/evening-strip/), [Marks in the log](https://galaxia5987.github.io/galaxia-fms/log-marks/): going through an evening, and marking a moment.
- [Clips](https://galaxia5987.github.io/galaxia-fms/clips/): one film to send to somebody.
- [Blur](https://galaxia5987.github.io/galaxia-fms/blur/): what is blurred before a film leaves the computer.
- [Room in the cloud](https://galaxia5987.github.io/galaxia-fms/doglog-room/): what goes to the cloud, how large, and its limit.

A match starts with a countdown ("Drivers, behind the lines", 3, 2, 1, GO) that the audience display, the alliance
station displays, field devices and lighting all count down to the same moment; robots are enabled at the end of
it. A game says what is counted, and Setup → Settings → Game can shorten it or turn it off.

A touch screen at each station can be a team E-stop display (Display → Team E-Stop): the team there E-stops its
robot during the match, or A-stops it before the match to sit out autonomous. The PLC's and field devices' stop
buttons always win over it. Its buttons work for a login that may stop robots, made from the display's own banner
and kept for 16 hours; every press is logged and kept in the journal.

Every robot's battery voltage, lost packets and round trip are logged every half second of every match, test
matches included. Run → Match Logs shows them by match or by team (`/match_logs/team/<number>`), with a connection
report for each match. Download there gives a zip file to send to a team: a replay page that opens in any browser
without the FMS (charts, a timeline to play back, the field's events), the robot's log as CSV, the events of the
match from the journal, and the result. "Download all" on a scheduled match gives every team's, a folder each.

A read API, an event stream and data exports are under `/api/v1`, described in
[docs/openapi.yaml](docs/openapi.yaml). Every event is also written to a file per day in a `journal` folder
beside the database. Webhooks send the same events to a program of yours, signed and retried;
they are set up on Setup → Webhooks and explained in [Webhooks](https://galaxia5987.github.io/galaxia-fms/webhooks/).

Matches can be recorded and streamed with OBS Studio: Galaxia switches OBS's scenes as the match goes, records each
match to a file named after it, puts the score bar over the camera as a transparent browser source, and starts and
stops a YouTube stream. It is set up on Setup → OBS and Streaming and explained in
[Recording and streaming with OBS](https://galaxia5987.github.io/galaxia-fms/obs-and-streaming/). With the field cameras, `galaxia-stream` sets OBS up, chooses
cameras and draws the match and the robot's values: [Livestreaming the cameras](https://galaxia5987.github.io/galaxia-fms/live-stream/).

Logins are off until you want them: every page is open, as on a practice field nobody else joins.
- They turn on with the first account (Setup → Accounts, on the field's own computer) or with an admin password (Setup →
  Settings). Displays, results and cameras stay open.
- Each field has its own accounts, with a role each: admin, field operator, field technician, scorer, referee, team or
  viewer. People join by scanning a QR code. The iPhone app signs in with them. See [Accounts](https://galaxia5987.github.io/galaxia-fms/accounts/).
- Programs use the API with an API token, made on the same page.

Setup → Back up and move puts the whole field in one file and restores it on another computer:
[Backing up and moving](https://galaxia5987.github.io/galaxia-fms/backup/).

## Building and running

1. Install [Go](https://go.dev/dl/) 1.26.7 or later.
1. Clone this repository and open a terminal in it.
1. Build with `go build`.
1. Run `./galaxia-fms` (`galaxia-fms.exe` on Windows) from the repository directory.
1. Open http://localhost:8080 in a browser (Google Chrome recommended). On Windows, `galaxia-fms.exe` opens in a window
   of its own; see [Field modes](https://galaxia5987.github.io/galaxia-fms/field-modes/#windows-of-their-own).

Startup options:

| Option | Default | Use |
|--------|---------|-----|
| `-dev` | off | Accept driver stations on every network address, for running without the field network |
| `-server-ip` | `10.0.100.5` | The address driver stations connect to |
| `-port` | `8080` | The web port |
| `-db` | `./event.db` | The event database file |
| `-forget-accounts` | off | Delete every account, for when nobody can log in ([Accounts](https://galaxia5987.github.io/galaxia-fms/accounts/)) |

Driver stations look for the FMS at `10.0.100.5`, an address fixed in the FRC Driver Station software, so on the
field the network adapter that goes to the field network needs that static address. Started on a computer that does
not have it, the FMS stops and says so. On Windows the address only exists while that adapter's cable is plugged in
and the switch at its other end is on. To run on a computer that is not on a field network, start with `-dev`.

A second copy can run beside the first for testing, when each has an address, a port and a database of its own and
neither is started with `-dev`. The commands are in
[Linux, a Mac, and building from source](https://galaxia5987.github.io/galaxia-fms/setup/linux-and-mac/#a-second-copy-for-testing).

Choose the game under Setup → Settings and edit games under Setup → Games. To check game files from a terminal:
`./galaxia-fms game validate games` and `./galaxia-fms game test games`.

Run the tests with `go test ./...`.

## Networking

Setup → Settings → Field has two settings, one for the access point and one for the switch, which make three
setups. [The field network](https://galaxia5987.github.io/galaxia-fms/field-network/) describes each, with what the switch and the FMS computer
need:

* **One ordinary network** (the default): nothing is configured automatically.
* **A Layer 2 switch**: the switch carries the team VLANs, set up once by hand, and a Vivid-Hosting access point
  with its practice-field firmware routes them and gives out the teams' addresses. The FMS configures the access
  point for every match and leaves the switch alone.
* **A Layer 3 Cisco switch**: Cheesy Arena's full setup, with a Vivid-Hosting VH-113 access point and a Cisco
  Catalyst 3500-series switch that the FMS reconfigures for every match. See upstream's
  [Advanced Networking wiki page](https://github.com/Team254/cheesy-arena/wiki/Advanced-Networking-Concepts).

With the access point configured, loading a match takes the previous match's teams off it, so their radios
drop and link again. **Keep teams on the access point between matches** stops that, for practising with the same
robots over several matches: a team stays on the access point when its station empties, and comes off only when
another team is given its station or it is given another station itself. After a restart, Galaxia FMS leaves the
access point as it finds it until a team is given a station, and then keeps only the teams it has put on since.

## Pre-match check

Before a match, each station's position number on Match Play is a light: green when the station is ready, red when
it is not, with what failed when you hover it. It checks that the driver station is connected in the right station,
the robot's radio and the robot are linked, the battery reads at least the set voltage (12 V unless changed), and,
when Galaxia sets up the access point, that the access point is active on the practice firmware (its version holds
`AP_PRACTICE`) with the team's network. A bypassed or empty station has no light. With driver stations in control
the FMS sees only the robot's radio, so that is all it checks. Setup → Settings → Pre-Match Check sets the voltage
(0 leaves the battery out) and the firmware text, and can make a red light stop the match from starting; otherwise
the light is advice.

## Field modes and the driver station app

Two Windows programs come with Galaxia; [Field modes](https://galaxia5987.github.io/galaxia-fms/field-modes/) explains both.

* **`galaxia-field.exe`**, on the FMS computer, switches the field between FMS mode and normal mode with one
  press: it flashes the VH-109 with the access point or the ordinary firmware through its API, sets the HP
  ProCurve switch's VLANs, gives the computer its addresses and starts Galaxia. Its Automation tab turns recipes
  ("count game pieces", "time while held", a start button, a station stop) into bindings, and new recipes are
  YAML files. It checks everything before a change and fixes what it can, puts the field back when a change fails,
  has a third mode where the driver stations enable their own robots, and a practice match timer. Its Network
  tab draws everything on the field network live, with the traffic along the cables, and sets per switch port and
  device what it can reach (the field, one robot, nothing) and what it may do in Galaxia and in the app. Its
  Connections panel shows what the field is still trying to reach (the radio, the switch, Galaxia, each robot and
  each field device) and what it is waiting for.
  Its Access tab lets people sign in on the field's Wi-Fi and reach the robot from there
  ([Who can reach what](https://galaxia5987.github.io/galaxia-fms/access/)).
  `galaxia-guard` keeps other computers out of the one it is put on, as the map says ([Which computers can open which](https://galaxia5987.github.io/galaxia-fms/computers/)).
  A programmer's laptop reaches the robot with `galaxia-join`, once somebody let it in ([A new computer](https://galaxia5987.github.io/galaxia-fms/joining/)).
* **`galaxia-ds.exe`**, on the driver station computer, puts the Driver Station (the FIRST Driver Station or
  the older FRC Driver Station), Elastic and an E-stop and A-stop panel on the screen you choose, with the
  station's live health under it, and shows and switches the field's mode.

Each release has a setup program for the field computer and one for the driver station computer. They keep your
settings, start the programs with Windows, and the programs then have an Update button:
[Installing and updating](https://galaxia5987.github.io/galaxia-fms/installing/).

Build them with `go build -ldflags -H=windowsgui -o galaxia-field.exe ./cmd/galaxia-field` and
`go build -ldflags -H=windowsgui -o galaxia-ds.exe ./cmd/galaxia-ds`. `galaxia-field.exe -simulate` tries the
field app without touching any hardware. Ready-built copies are on the repository's Releases page; changing the
version in `VERSION` on main (or pushing a `v*` tag) publishes a new release.

## Mock SystemCore

[mock-systemcore/](mock-systemcore/) sets up a Raspberry Pi 5 with the FIRST SystemCore image, a CAN HAT and a
CANivore as a robot controller for this field, for teams still waiting for a SystemCore: the team address
(10.TE.AM.2), the CAN buses robot code expects, and a battery voltage for the Driver Station and the FMS.
`galaxia-sc-setup.exe`, in each release, downloads the SystemCore image, sets it up for the team number and writes the
SD card, which then sets the Pi up by itself at its first start. It also takes an image you have, or a card already written. The folder's README has that and the
same steps by hand.

## Field devices

[field-devices/](field-devices/) has code to put on an ESP32 or a Raspberry Pi as it is: the board joins the field
devices' Wi-Fi, finds the FMS and waits on Setup → Devices to be approved, with a button, a counter and a light
ready to bind. The [SDKs](sdk/) and [examples](examples/) go further.

## Licence

Galaxia FMS is a modified version of Cheesy Arena and is covered by Team 254's licence terms in
[LICENSE](LICENSE), which allow use for testing, scrimmages, off-season events and evaluation, and restrict
redistribution of modifications. Read [NOTICE.md](NOTICE.md) before reusing this code.

## Acknowledgements

[Patrick Fairbank](https://github.com/patfair) and Team 254 wrote Cheesy Arena, with
[many contributors](https://github.com/Team254/cheesy-arena/graphs/contributors). Galaxia FMS exists because
they published it.
