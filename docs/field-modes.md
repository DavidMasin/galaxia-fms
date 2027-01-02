# Field modes and the driver station app

Two small Windows programs sit beside Galaxia FMS:

| Program | Runs on | Does |
|---------|---------|------|
| `galaxia-field.exe` | the FMS computer | Switches the whole field between **FMS mode** and **normal mode** with one press: the radio's firmware, the switch's VLANs, this computer's address and Galaxia FMS itself. Adds field automation. Answers the driver station app. |
| `galaxia-ds.exe` | the driver station computer | Gives one screen (you choose which) to the Driver Station, Elastic and a stop panel with E-stop and A-stop, and keeps them there. Shows the field's mode and can switch it. |

Both keep their settings in a YAML file: beside the program, or in the data folder when they were installed with the
setup program, which also starts them with Windows and gives them an Update button ([installing.md](installing.md)).

### Windows of their own

On Windows, `galaxia-fms.exe`, `galaxia-field.exe` and `galaxia-ds.exe` are desktop programs: each opens its own
window with its own icon and title and no browser bar or tabs, and shows in the taskbar under its own name. The page
inside is drawn by WebView2, the Edge engine that Windows 10 and 11 already have (code in `desktop/`). The pages are
still served as before, so tablets, phones, the audience display and other computers open them in a browser.

- **Closing the window closes the program.** It asks first, since the driver station apps, phones and tablets lose
  it (and says so when a match or a mode change is running). When the field app stops Galaxia FMS it closes it
  without asking.
- **Starting a program again** brings its open window to the front instead of starting a second one.
- **Galaxia FMS** no longer leaves a console window open when it is started by a double-click, by the field app or by
  `start-simulation.bat`; its log goes to `galaxia-fms.log` beside the database. Started from a Command Prompt it
  logs there as before, and `galaxia-fms game ...` works as always. `-no-window` starts it without a window.
- Without WebView2 (rare: very old Windows 10), the field and driver station apps fall back to Edge or Chrome in app
  mode as before, and Galaxia FMS opens no window.
- The icons, names and versions in the .exe files come from `rsrc_windows_amd64.syso` files that
  `tools/winres` writes (`cd tools/winres && go run .`); the release workflow runs it so the version is current.
  The icons themselves are drawn by `tools/brand/make_logos.py`.

## Building them

```bash
go build -ldflags -H=windowsgui -o galaxia-field.exe ./cmd/galaxia-field
go build -ldflags -H=windowsgui -o galaxia-ds.exe ./cmd/galaxia-ds
```

`-H=windowsgui` keeps a console window from opening. Each writes a log beside itself (`galaxia-field.log`,
`galaxia-ds.log`; the simulated field its own, `galaxia-field-simulated.log`). A release's Windows bundle has both.

Put `galaxia-field.exe` in the same folder as `galaxia-fms.exe` on the FMS computer. `galaxia-ds.exe` can live
anywhere on the driver station computer.

Start `galaxia-field.exe` only on the FMS computer, also when its folder is shared. Opened over the network from another
computer, it would be a second field app for the same field, so it asks first; answer No.

## The modes

What the modes are, as Vivid-Hosting describes them for a VH-109
([Practicing At Home](https://frc-radio.vivid-hosting.net/overview/practicing-at-home),
[VH-109 to VH-113 Conversion](https://frc-radio.vivid-hosting.net/access-points/vh-109-to-vh-113-conversion)):

| | FMS mode | Normal mode |
|---|---|---|
| Field VH-109 firmware | the access point (practice) variant | the ordinary radio firmware, set to **Access Point mode** for one team |
| Radio's address | `10.0.100.2` | `192.168.69.1` (its fixed management address on the wired port) |
| Robot radio | linked to its team's SSID, which Galaxia sets per match | linked to the field VH-109 as at home |
| Switch | each station port in its own VLAN (10 to 60), the access point port a trunk carrying them tagged and the field VLAN untagged | every port in the field VLAN, nothing tagged |
| FMS computer | `10.0.100.5`, plus `192.168.69.5` to reach the radio in either mode | the same |
| Galaxia FMS | started | left as it is, but turning driver stations away |

The field VLAN is VLAN 1 on David's ProCurve 1700-24 (the only VLAN its own address can be in), and VLAN 100 on
a ProCurve with a command line. The FMS computer's port and the switch's own address stay in it in both modes, so the app never cuts
itself off from the switch half way through. All of this is in `galaxia-field.yaml` and on the app's Setup tab;
nothing about the modes is fixed in code.

Which cable goes into which switch port is on Setup → Switch ports and on the first-run guide's Cables page: a table
made from the profile (the ports, the internet ports once the internet is set up, and ports named on the Network tab)
with each port's VLANs in each mode, so it always matches what the app sets.

**Galaxia in normal mode.** Normal mode leaves Galaxia running if it was, but has it turn every driver station
away (the same setting as below), and the field app keeps it that way while Galaxia runs in normal mode, even when
Galaxia is started by hand. The FIRST Driver Station looks for an FMS at `10.0.100.5`, which a driver station
computer with a field address (to see the field app) can reach in normal mode; without this it would connect, show
FMS, and leave its robot for Galaxia to enable. Switching back to FMS mode turns the setting off again.

### FMS mode with the driver stations in control

A third mode, **FMS mode, driver stations in control**, keeps everything of FMS mode (the access point firmware,
the VLANs, Galaxia running and setting up the access point for the loaded match) but lets each Driver Station
enable and disable its own robot, as away from a field. Galaxia does this by turning driver stations away (the
setting **Driver stations in control** on Setup → Settings, which the mode turns on): a Driver Station that cannot
reach the FMS runs on its own. Switching between it and FMS mode only flips that setting, since the radio and the
switch are already right. Load a match with your team in its station, so the access point has the team's network.

While it is on, the FMS's E-stops and A-stops do nothing: the driver station app's E-STOP presses the Driver
Station's space bar instead, and Match Play says that the driver stations are in control. A match can still be
started, for its timer and score: since Galaxia cannot see the robots through their driver stations, a robot counts
as connected once the access point says its radio is linked (or, if Galaxia does not set up the access point, once
its team is in the station). A profile saved before
this mode existed gets it the next time the field app starts (`driver_stations: own` on a mode that starts the FMS).

The field app's Connections panel and Network tab follow each robot by its radio in this mode, as Galaxia does, not
by its driver station: a robot is connected once its radio is linked to the field radio, and waiting for that until
then. Galaxia turns the driver stations away on purpose, so the robot's code and battery show only on its own
Driver Station.

**Why the VLANs stay.** It is the same firmware as FMS mode, so nothing is flashed between the two. What decides who
enables a robot is whether its Driver Station reaches the FMS: one that opens its connection to `10.0.100.5` hands
enabling to the FMS, one that cannot runs on its own. The VLANs do not decide that, and taking them away would not
work with this access point:

- The access point puts each team's SSID in its station's VLAN (10 to 60) and gives out that team's `10.TE.AM.x`
  addresses there. A station port in the field VLAN instead would leave its Driver Station on the field network,
  with no address from the access point and no way to the robot, which is in another VLAN.
- On the field network a Driver Station is closer to the FMS, not further from it, and it would share that network
  with the field devices and the switch's own page.
- On the ProCurve 1700-24 every VLAN change is clicks on its web page, so each switch between the two modes would
  be several minutes of clicking instead of one Galaxia setting.

A network where every port reaches every other port is normal mode: the ordinary radio firmware, one team's robot.

## When something is wrong

The top of the field app's Field tab says what is wrong now, what to do first, and has a button where the app can do it:

- **This computer:** the field cable is out, the network adapter has another name (a USB adapter in another port), or it
  does not have its field address.
- **The switch:** it answers at another address than Setup says, its ports are set for another mode than the radio is in,
  or it does not answer. Ports are compared on a ProCurve 1700.
- **The field radio:** off or unplugged (from its switch port), starting, silent, on firmware of no mode, or in normal mode
  set for another team or key than the Radio tab has. A missing key for the robot's Wi-Fi is
  listed too, since normal mode cannot be set without it.
- **Galaxia:** not running in a mode that needs it, not set up for this radio, or not letting the app in.
- **Around the field:** the firewall, the field Wi-Fi router, the internet, and a second Galaxia Field running on another
  computer.

One fault often hides everything behind it, so what only follows from another problem is not listed. Robots and driver
stations that have not connected yet are listed apart, under what the field waits for. The number on the Field tab counts
what is to be put right.

A cable that goes to a home's or a school's network is not taken for the field's: the app says which network it is on,
and the first-start guide does not choose it.

The app only looks, every few seconds; the switch's VLANs every half minute, or every two minutes once they are right.
A switch that does not answer is looked for less and less often, up to every five minutes. Nothing is changed until
somebody presses a button, on the field computer. Setting the switch is held like a mode, and whatever could cut robots
off is refused while a match runs or when Galaxia does not say whether one does. The code is `fieldctl/problems.go`.

## Switching

On the Field tab, **press and hold** the mode's button for a second (or do it from the driver station app). The
hold is there because a change flashes the radio. The app then runs these steps and shows each one live:

1. **Leave the robot's network** (FMS modes). Takes off the address that [Reach the robot](#reach-the-robot) gave this
   computer, or that somebody typed. If Windows keeps it, the change stops here, before anything else is touched.
2. **This computer's address.** Set with `netsh`, which needs an administrator: the app asks Windows for that when
   it starts. Skipped when the address is already right.
3. **Switch VLANs.** With the ProCurve driver the app logs into the switch (Telnet, or SSH) and sends the
   commands below, then `write memory`. With the manual driver it shows the VLAN table and waits for **Done**.
   Ports the field does not use are left alone where somebody put them in a VLAN of their own; see
   [below](#ports-that-are-not-the-fields).
4. **Radio firmware.** The app finds the radio at either mode's address and asks its API what it runs. If it is
   not this mode's firmware, it uploads the firmware file to the radio's `/firmware` endpoint (the
   [frc-radio-api](https://github.com/patfair/frc-radio-api) that runs on Vivid-Hosting radios), then waits for
   the radio to come back on the other side, up to six minutes. **Do not unplug the radio while this runs.**
5. **Radio as an access point** (normal mode). Sends `{"mode":"TEAM_ACCESS_POINT","teamNumber":...}` to the
   radio's `/configuration`, so the robot's radio links to it.
6. **Start Galaxia FMS** (FMS mode).
7. **Galaxia's field network** (FMS modes). Galaxia is set to configure the access point for every match (it routes
   and gives out the teams' addresses) and to leave the switch alone: "Configure the Layer 3 switch" sends Cisco
   commands, which a ProCurve refuses. See [field-network.md](field-network.md#a-layer-2-switch-the-access-point-routes).
8. **Who enables robots** (FMS modes): the FMS, or the driver stations themselves.
9. **Check everything.** The radio answers in the new mode, the FMS answers, and driver station control is right.

### Ports that are not the field's

A switch may carry more than the field, such as a school's internet on two ports in a VLAN of their own. On a ProCurve
1700, whose whole port table the app sets, it reads every port first:

- A port that the field does not use, in a VLAN that the app does not set up, stays there. **What changes?** and the
  change's log say which: "Ports 22-23 are in VLAN 900, which Galaxia did not set up for them, and stay there." The same
  goes for a spare port that somebody put in the internet's VLAN by hand.
- A port that the field does need, in such a VLAN, stops the change before anything on the switch or the radio is
  changed, and the app says which port it is and what to do. It never moves one by itself.
- When the app cannot read the switch, the steps to do by hand name only the ports the field uses.

The other switches are only ever sent the ports that the field uses. Try it with `-simulate -simulate-fault other-vlan`.

A step that finds things already right is skipped, so running a mode again is a quick check. Moving between two
modes with the same VLANs leaves the switch alone. **What changes?** on a mode shows the switch commands before
anything is sent.

### Checks before a change

Holding a mode's button first runs the checks (**Check** shows them any time): the firmware file, whether the radio
and the switch answer, the network adapter, the Galaxia program, Galaxia's field network settings, its admin
password and the Windows firewall. When all are green the change starts at once; otherwise the list is shown, with
a button for each problem the app can fix itself (Galaxia's network settings, the firewall rules, the admin
password), and the change waits for **Switch anyway**.

**The admin password.** With one set in Galaxia, only the admin login can start a match: phones, tablets, scorers
and referees cannot. The field app sets it through Galaxia and keeps the admin API token Galaxia makes for it, so it
is not locked out. Add scorer and referee logins on Galaxia's Setup → Accounts.

**The firewall.** "Open it" adds two inbound rules, named `Galaxia FMS (web, devices)` (TCP 8080, 8083, 1883, 8770,
1750) and `Galaxia FMS (driver stations, beacon)` (UDP 1160, 8771).

### When a change is refused

A change is refused before anything is touched, on the page (the mode's button is greyed, with the reason under it)
and for the driver station app alike, when:

- **a match is running in Galaxia** (from its countdown to its end): moving the VLANs or flashing the radio would
  cut every robot off. Wait for the match to end, or abort it on Match Play. Running the mode the field is already
  in is still allowed, since it only puts right what is not.
- **the mode's firmware file is missing** and the radio does not already run that firmware. Going between FMS mode
  and FMS mode with the driver stations in control needs no file: it is the same firmware.
- another change, or the Network tab's Apply, is still under way.

Setup cannot be saved, and no firmware file added, while a change is under way.

The switch step reads the switch first (on a switch it can read, such as the ProCurve 1700): what the switch says
counts for more than the mode the app remembers setting, so VLANs changed on the switch's own page since are
caught. Pressing **Done** while the switch still reads differently goes on, with a line in the step's log saying
what differs.

### When a change fails

A change that fails or is cancelled part way offers **Put it back to** the mode the field was in, which runs that
mode's steps; the ones the failed change never reached find things right and are skipped. A radio that was being
flashed is waited for as usual.

### The setup guide

The first time the field app opens it walks through the network adapter, the switch, the radio's password and
firmware, the field devices' Wi-Fi, the firewall and Galaxia's admin password. **Setup guide** on Setup opens it
again.

### Radio firmware files

Download both from Vivid-Hosting: the practice access point variant for FMS mode
([FMS AP firmware releases](https://frc-radio.vivid-hosting.net/access-points/fms-ap-firmware-releases)) and the
ordinary VH-109 firmware for normal mode
([firmware releases](https://frc-radio.vivid-hosting.net/overview/firmware-releases)). Put both image files in a
`firmware` folder beside `galaxia-field.exe`. The app tells them apart by name: a name with "practice", "AP" or
"access point" in it is the FMS mode image, any other is the normal mode image. Choosing a file for a mode on the
Radio tab works too, and wins.

FMS mode with the driver stations in control has no firmware of its own: it shares FMS mode's radio (its address,
file, version text and checksum; `radio_from: fms` in the profile), so the Radio tab shows FMS mode's file for it and
the file is chosen once, on FMS mode. The Radio tab also shows a file found in the firmware folder by name.

The radio checks each image against a SHA-256 once it has decrypted it. The checksums of the current releases are
built in (practice AP 1.2.9 `31a98e7a…2b4b`, radio 2.0.1 `77575f49…6315`), so nothing needs pasting. For another
release, paste its SHA-256 on the Radio tab or put a `.sha256` file beside the image: an image whose name gives another
release and has no checksum of its own fails the "Radio firmware file" check instead of being sent with the wrong
one, and of several images in the firmware folder the app takes the newest one whose checksum it has.

Vivid-Hosting notes that releases since 1.2.0 use a new inner key: a radio on 1.2.x only takes other 1.2.x
images. Use current releases for both modes.

### The robot's radio (the Radio tab)

The robot radio, a VH-109 in robot radio mode, joins the 6 GHz network named after its team number with its key,
wherever that network is. The field app keeps one team number and key for it (`robot_radio:` in the profile, the
**Radio** tab), and uses them everywhere, so a robot radio programmed once links in every mode:

- **Normal mode.** The field radio is made an access point for that team with that key (both the mode change and
  **Give the field radio the saved team and key** on the Radio tab do it). Its 2.4 GHz key is the robot radio's
  2.4 GHz key.
- **FMS mode.** Galaxia gives the field radio each team's network before each match, with the team's WPA key from
  its team list. Each switch to FMS mode gives Galaxia the robot radio's key for its team (adding the team when it is
  missing), and **Give Galaxia the key** on the Radio tab does the same. Other teams' robot radios need the key
  Galaxia has for them (Setup → Teams in Galaxia).
- **The robot radio.** Cable its DS or RIO port into a spare switch port on the field network, with the field in
  FMS mode (in normal mode the field radio has the same management address, 192.168.69.1), then press **Check** and
  **Program**. The app sends `{"mode":"TEAM_ROBOT_RADIO","teamNumber":...,"wpaKey6":...,"wpaKey24":...}` to the
  radio's `/configuration` and waits for it to come back as that team. It refuses a radio that answers as an access
  point or with the field firmware. "A visiting team's radio" programs another team's radio with Galaxia's key for
  it, without saving either.

Keys are 8 to 16 letters and digits, as the VH-109 takes them; an empty 2.4 GHz key uses the 6 GHz one. The radios
report only a salted hash of each key, which the Radio tab's **Where it is set now** checks against the saved key.
A profile saved before the Radio tab existed takes normal mode's team number and key.

### The switch: HP ProCurve 1700-24

David's switch is a ProCurve 1700-24 (J9080A). Its Management and Configuration Guide gives it a web page and
nothing else to change it with: no command line, Telnet or SSH, and a read-only SNMP agent, on from the factory.
So with the `hp1700` driver (Setup → Switch):

- **A mode change sets the VLANs on the switch's page itself** (`fieldctl/hp1700web.go`), sending the same forms a
  browser does, in an order the page allows: first every VLAN gets the ports it gains (VLANs → VLAN Setup, adding
  the VLAN when the switch does not have it), then each port's PVID, VLAN Aware and Packet Type All (VLANs → VLAN
  Port Config: the PVID is the VLAN of the untagged frames it receives), and only then do ports leave the VLANs they
  are no longer in, since a port cannot leave VLAN 1 before its PVID changes. It reads each page back after Apply,
  then checks the whole layout over SNMP (Q-BRIDGE-MIB). It refuses a layout that would take the FMS computer's port
  off VLAN 1, which would cut the app off from the switch.
- **If the page cannot be driven** (wrong password, page unreachable, the switch did not keep a change, or SNMP
  still reads something different), the step says why and **falls back to the clicks**: the app lists only what
  differs and **goes on by itself** once the switch has them; **Done** on the step goes on without that. With
  nothing to change (moving between FMS mode and its driver stations' variant, say) the step is skipped.
- **How the page works** (read from David's 1700-24 on 2026-12-11): the browser makes up its own session number,
  a cookie `seid`, and logs in with `POST /login.html` `password=...`; every form posts to its page with a
  `?session=N` that the switch bumps with each page it serves, so each form goes to the address its page just gave.
  A VLAN is opened by its place in the VLAN Setup list, not its number, and its member ports are checkboxes named
  `R` and 15+port in hex (port 1 `R10`, port 24 `R27`). VLAN Port Config posts the whole table at once.
- **The field network is VLAN 1.** "The switch management interface is on VLAN 1 (this cannot be changed)", so the
  FMS computer's port must be in VLAN 1 to reach the switch at all; the access point's port carries VLAN 1
  untagged and the stations' VLANs tagged. A profile made before the app knew the switch was moved from VLAN 100
  to VLAN 1 when it was first loaded, and choosing the driver on Setup does the same.
- **Its address** is 192.168.2.10 from the factory; this field's switch is set to 10.0.100.3 (System → IP Address,
  VLAN 1), on the field network, which is the default on Setup. A profile that still has a 192.168.2.x address
  gives the FMS computer 192.168.2.5 beside its field address to reach it. The page's password goes on Setup
  (empty from the factory); the app logs in to the page with it to set the VLANs.
- **The network map** reads each port's link and the MAC addresses learned on it over SNMP (IF-MIB and the bridge
  MIBs). On the map, a port cannot be switched off (the guide has no way to) or follow a team (that would need
  a change on the page before every match); everything else works, and a port's network rule is set on the page
  too (or, when that fails, shown as clicks and marked done once the switch has it).
- **Not yet seen on the switch itself:** an Apply sent by the app (the pages were read, nothing applied), whether
  it answers SNMP v2c with the read community `public`, and that a port in several VLANs sends its PVID's VLAN
  untagged and the others tagged (the access point's trunk relies on
  it; the guide does not say). The SNMP check reports a trunk that sends a station's VLAN untagged.

### The switch: HP ProCurve with a command line

ProCurve switches set VLANs per VLAN. For FMS mode, with the default ports (stations on 1 to 6, the access point
on 7, the FMS computer on 8, the field devices' Wi-Fi on 9), the app sends:

```text
configure
vlan 10
name "RED1"
untagged 1
tagged 7
exit
...
vlan 100
name "FIELD"
untagged 7-9
exit
write memory
end
```

and for normal mode `vlan 100` / `untagged 1-9`, then `no tagged 7` in VLANs 10 to 60. A port is untagged in one
VLAN only, so making it untagged in its new VLAN takes it out of the old one.

To let the app reach the switch:

- Give the switch an address in VLAN 100, such as `10.0.100.3`, from its console or menu
  (`vlan 100 ip address 10.0.100.3 255.255.255.0`). Telnet is on by default on ProCurve switches; SSH needs
  `crypto key generate ssh` and `ip ssh`. The app also speaks the older ciphers these switches use.
- On Setup, choose the ProCurve driver, the protocol, the address and the manager password (leave the user name
  empty if the switch has none), then **Identify the switch**: the app logs in, reads the model from
  `show system-information` and fills it in. Nothing is changed by identifying.
- ProCurve 1700, 1800 and 1810 switches have no command line, only a web page. The 1700 has its own driver (above);
  with the others, keep the manual driver: the app shows what to set and waits.

## Field automation

The Automation tab turns what you want into Galaxia bindings, without writing YAML. Each card is a **recipe**:
pick the sensor, the score element and the alliance, see the binding it makes, and press **Add to Galaxia**. The
binding goes into the binding set in force (the game and field profile chosen in Galaxia), where the Bindings page
shows it too. Built in:

| Recipe | Makes |
|--------|-------|
| Count game pieces | a counter or beam break that increments a score element |
| Time while held | a switch that runs a timer element while it reads 1 |
| Mark it done | a button that sets a yes/no element |
| Start button | a button that starts the match |
| Ready-to-start button | a button that must be pressed before each match can start, with "Require the start button" on in the FMS's Settings > Field |
| Station stop button | an E-stop or A-stop for one station |

Recipes are files in the `automations` folder beside the app. To add one, copy a recipe and change it; it is a
card the next time the tab opens. A recipe has a title, an icon, a description, the questions it asks (`needs`),
and the bindings, written as Galaxia binding YAML with the answers filled in by Go templates:

```yaml
title: Count game pieces
icon: "🔢"
description: A beam break or a counter adds one to a score element for every piece it sees.
needs:
  - { id: sensor, kind: device_channel, label: Sensor, types: [counter, digital] }
  - { id: element, kind: score_element, label: Score element it counts, types: [counter, number] }
  - { id: alliance, kind: alliance, label: Alliance that scores }
inputs:
  - id: "count-{{.sensor.device}}-{{.sensor.channel}}"
    device: "{{.sensor.device}}"
    channel: "{{.sensor.channel}}"
    action: { score: "{{.element}}", op: increment, alliance: "{{.alliance}}" }
```

The kinds of question are `device_channel` (`.x.device`, `.x.channel`, `.x.type`), `score_element`, `alliance`,
`station`, `phases` (a list; `{{join .x ", "}}`), `choice` (from `choices`) and anything else as text. A score
element counted per robot gets a robot question of its own. The device itself is any Galaxia field device: see
[devices.md](devices.md) and the [first sensor tutorial](tutorial-first-sensor.md).

## The driver station app

- **Screen.** The app draws your screens as Windows arranges them. Click one; **Identify screens** shows each
  screen's number on it. **Arrange now** starts the Driver Station and Elastic if they are not running (the Driver
  Station often starts Elastic itself, so the app waits a moment first), then puts the Driver Station along the
  bottom at its own size, the stops along the right edge, and Elastic over the rest. It can do this when it starts, and
  put a window back when it leaves that screen. The app looks for the FIRST Driver Station
  (`C:\Program Files\FIRST Driver Station\FirstDriverStation.exe`) first and the older FRC Driver Station
  (`C:\Program Files (x86)\FRC Driver Station\DriverStation.exe`) after it, and finds either one running;
  **Settings** takes another place.
- **Station and stops.** Choose the station you drive from. The stop panel is a Galaxia device: the first time
  the field is in FMS mode, the field app approves it and binds its E-stop and A-stop to your station, and does so
  again when you change station. A press then stops your station through the FMS and latches, as the Driver
  Station's own stop does. When the FMS is not running, E-STOP presses the Driver Station's space bar instead, and
  A-STOP is off. **Outside a match with the FMS the keyboard's space bar is the primary E-stop**: the Driver Station hears it from
  any window while the robot is enabled. In a match with the FMS it ignores its keys, as
  [WPILib says](https://docs.wpilib.org/en/latest/docs/software/firstdriverstation/first-driver-station-introduction.html), and the
  field's stops and this panel are the ones that work.
- **Field.** The field app is found on the network by itself (a UDP beacon on port 8771). If it is not, type its
  address, such as `10.0.100.5:8770`. The current mode shows at the top, and a held button switches it.

- **Reach the robot too.** Puts Galaxia Join on this computer, which gives it its address on the robot's network by itself,
  once it was let in ([joining.md](joining.md)). While it waits, this stands at the top of the page with the code to compare in large
  letters. Where the app finds that this computer has no address for the robot, the same button is offered there.

### Arranged for what the field is used for

**Arrange for** follows what Galaxia says the field is used for (programming, driver practice, an event), or stays on what you
choose. The Driver Station and the stops are in the same places each time; only what is beside them changes.

| Arranged for | Over the Driver Station and the stops |
|---|---|
| **Match** | Elastic, and nothing else |
| **Driver practice** | the strip, and Elastic below it |
| **Programming** | the strip; below it the code editor (three fifths of the width) and Elastic. With a second screen the editor has that one |

For programming, **Over the Driver Station** says which program stands there in place of Elastic: Tuner X, AdvantageScope, any other
that is open now (choose it from the list), or nothing. The app remembers it and starts it if it can; one from the Microsoft Store
other than Tuner X has to be open already. The editor can be left where it is. The app places an editor that is
open (VS Code with WPILib, VSCodium, Cursor, IntelliJ IDEA) and never starts one. When the field's use changes, windows
wait for **Arrange now**, since somebody may be typing in one of them. With Galaxia before 1.3.0 it is **Match** until you choose.

**The strip** is one line along the top of the driver station's screen. Windows keeps that line free, so a window that fills the
screen ends below it. It shows what is known and leaves out the rest:

- the robot: disabled, enabled and how, E-stopped, or what is missing (its radio, its computer, its code), and its battery;
- the practice clock and the driver, while a practice run is prepared or goes on;
- the code that runs: its branch, its commit, and whether it was built with changes that were not committed;
- the cameras of this computer: that they are recording, that a film was saved, or what is wrong with one of them. While
  something is recorded, **Mark this moment** puts a mark on the film, with a press of the mouse;
- how long this computer may still reach the robot, with **Ask for more** near its end, where the field can be asked;
- the field's sensors, on or off, or their number.

On a narrow screen it ends with "and 3 more"; what needs a look is left out last. A press on a part opens Galaxia's page about it, and
**×** takes the strip away until the next **Arrange now**. The strip only shows: it stops nothing, and the robot's state comes over
the network a moment late (older than two seconds it says "On, may be enabled"), so look at the Driver Station before going near the robot. It needs WebView2.

### The stops

They stand along the right edge of the screen, out to its last pixel, so that the mouse only has to be pushed to the right. Windows
keeps their column free and nothing covers them: the Driver Station takes 1280 pixels (at 100 %), and where that leaves no room beside
it the stops end above it. While the field is in an FMS mode and Galaxia has not linked
them yet, they say "May stop nothing in a match: use the field's E-stop". A press acts at once, whichever window has the keyboard, and the button then says what became of the
robot: **"The robot is E-stopped"**, **"The robot is disabled"**, **"STILL ENABLED: press the space bar"**, or that Galaxia does not know. In normal
mode it knows only while it hears the robot (the [Robot page](robot-data.md)).

The key that E-STOP presses goes to every window that listens, so a space may appear where you were typing.

**In normal mode** Galaxia cannot stop a robot, and the stop panel says so. E-STOP presses the space bar of the Driver Station on this
computer, so it stops **only the robot this computer drives**, and nothing if the Driver Station is not open or the robot is not enabled. There is no
A-STOP then. Whoever stops with the space bar can take the stops away for normal mode (**Show the stops in normal mode too**); they
come back by themselves in the FMS modes.

### Recordings

**Recordings**, at the top of the app, opens a window with every film that the cameras' program on this computer has made
([cameras.md](cameras.md)). It takes the room of the dashboard and the code editor, and leaves the strip, the stops and the Driver
Station free. Close it, or press on another window, to have the dashboard back.

- The list stands by evening, the newest first (an evening goes on until 5 in the morning). Each recording has a picture, its time and
  length, the lowest battery, the code that ran and its alerts, where the robot told them.
- Search by a name, a driver, a team, the code or the time, or choose one kind, only the kept ones, or only those with alerts.
- A press opens a recording. **Compare**, on two of them, shows both side by side. **Keep** marks one that is never deleted by itself.
- Keys: the arrows go from one to the next, **O** opens, **C** compares, **S** keeps, **/** searches. The space bar and Enter do
  nothing of their own here, because the Driver Station hears them from this window too.
- Until a recording's picture is made, its place names the cameras.

If the cameras' program does not run on this computer, the window says how to start it, and goes on by itself when it runs. With one
of version 1.3.0 it shows a plain list; press **Recordings** in the app again to come back to it from a film.

### Who may use the app's page

The app's page at `http://localhost:8780` answers to its own windows and to a browser on this computer. A page from anywhere else,
also from another program on this computer, can neither read it nor press anything on it, and cannot show it inside itself.

### Letting this computer change the field

Any computer on the field network may watch the field. To change it from this app, sign in to Galaxia on the driver
station computer with an account that may change the field's mode, or allow the computer on the field app's Access tab,
where it shows after the first try. Or set a field key on the field app's Setup and type the same key here. See
[access.md](access.md). Setup itself is only open on the FMS computer.

### Ready to drive?

The top of the page goes through everything between this computer and the robot, in the order it has to work: the
network cable, this computer's address, the field app, the FIRST Driver Station, the robot's radio, the robot's
computer, the robot code, and where the E-stop button goes. The first that is not right says what to do; the ones
behind it wait. The stop panel shows the same next step under its buttons (in normal mode after what Galaxia cannot do). The app asks for the
station the first time the field is in an FMS mode, since normal mode has none; until one is chosen, its stops act for Red 1. In an FMS mode with a team at the port it is plugged into, a
button offers that station.

Some have a button. Those that change this computer's network ask first, then Windows asks to allow it:

- **This is Blue 2:** the cable is in another station's port than the app is set to; the app, with its stops, moves there.
- **Get the address by itself:** in an FMS mode a station's port gives the address, and a fixed one gets in its way. The
  fixed address is kept in `galaxia-ds.yaml`.
- **Put ... back:** puts that fixed address back in normal mode.
- **Add an address for the robot:** in normal mode, adds a free address on the robot's network (10.TE.AM.x).

The last three are refused while the field app says that a match is running, or answers without saying so. If the field
app does not answer at all, they are refused as long as this computer reaches Galaxia, since its address then works.
When neither answers they work, because a wrong address is often why. With several network cables in this computer, the
app changes only the one that has an address of the field or of a team, and otherwise asks to take the others out.

Nothing is changed without a press. An older field app does not say which team normal mode is for; the robot's address,
computer and code are then not looked at.

### Live health beside the stops

Under the stop buttons the driver station app shows its station's links, refreshed every second: in the FMS modes
from Galaxia (the team, whether the Driver Station reached the FMS, the radio and robot links, battery voltage,
trip time and lost packets, and any stop in force), and in normal mode whether a robot is linked to the field
radio. The field app reads them from Galaxia's `/setup/field/stations`, with its admin token once logins are on.

## Practice timer

**Timer** in the field app (and **Practice timer** in the driver station app) opens a match timer for practice in
normal mode, when Galaxia is not running matches: pick a game (the built-in ones, or any in the `games` folder
beside the app), and Start, Pause and Reset. The phases count down with their colours and Galaxia's sounds (from
`static/audio` beside the app; a beep without it). Every screen that opens it shows the same timer, so a phone, the
driver station and a TV agree; starting and stopping it from another computer takes the same as changing the mode
(see [access.md](access.md)). It does not
enable robots: the Driver Station does. Where the [field cameras](https://github.com/Galaxia5987/galaxia-fms/tree/main/field-devices/camera) run, they record each run of
the timer.

## Wireless field devices

ESP32s, Pico Ws and Raspberry Pis join the field over Wi-Fi through their own 2.4 GHz access point, not the VH-109,
which is for robots. Any cheap Wi-Fi router set to access point (bridge) mode will do: plug one of its LAN ports into
port 9, which stays in the field VLAN with the FMS in every mode, so devices work in FMS mode and normal mode alike.
Nothing else on the field VLAN hands out addresses (in normal mode the station ports join that VLAN too, which is why
Setup's cable table says to give a driver station a static address there if it cannot reach its robot), so name its network `galaxia-devices` with the password `galaxia-field` (what that
code expects), and let the access point's DHCP give out `10.0.100.100` to `10.0.100.199`, or set the devices'
addresses by hand. Devices connect to the FMS at `10.0.100.5`, MQTT port 1883 (allow it in the FMS computer's
firewall). Ready-to-run code for an ESP32 and a Raspberry Pi is in [field-devices/](https://github.com/Galaxia5987/galaxia-fms/tree/main/field-devices). A board with
no Wi-Fi, such as an Arduino Uno, plugs into the FMS computer's USB instead ([USB serial](devices.md#usb-serial)).
The kits: [ESP32 / Arduino](https://github.com/Galaxia5987/galaxia-fms/tree/main/sdk/arduino), [Pico W](https://github.com/Galaxia5987/galaxia-fms/tree/main/sdk/micropython), [Raspberry Pi /
Python](https://github.com/Galaxia5987/galaxia-fms/tree/main/sdk/python).

Phones and tablets on the same Wi-Fi open Galaxia at `http://10.0.100.5:8080`: scoring and referee panels,
displays, and `/panels/element`, which makes the phone a field element of its own (a +1 button, a hold button and
a light) that can never start a match ([devices.md](devices.md#phones-and-tablets-as-field-elements)).

Referee tablets: the head referee opens `/panels/referee` (every foul and who called it, the score to review,
cards, Commit & Post) and each line referee `/panels/referee?hr=false` on their phone, which asks for their name
once. The field app's "Screens on the field Wi-Fi" and Galaxia's Setup → Displays have QR codes for both;
that page also has one per scoring panel. If Galaxia has logins, each phone logs in once with the referee role.

### Screens on the Wi-Fi: the audience display on a TV

The same Wi-Fi serves screens. A TV, projector laptop or phone that joins `galaxia-devices` opens the audience
display, and every other display, from Galaxia at `http://10.0.100.5:8080`, with nothing to set up: port 9 is on the
field network in every mode, the firewall rules from Setup already let port 8080 in, and displays need no login.
The field app's Field tab (**Screens on the field Wi-Fi**) and Galaxia's **Setup > Displays** (also
**Displays > On a TV or phone**) list them with a QR code each. The audience display is offered on black
(`background=%23000`) rather than the chroma-key green it has for a video overlay. Opening `/display` on a TV once
and choosing what it shows from Setup > Displays means the TV never needs its address typed again.

Two things stop it, and the Network tab says so when it sees either: a rule that keeps port 9 out of Galaxia (block
single devices instead), and a Wi-Fi router in router mode with a network of its own, which hides everything on its
Wi-Fi behind its own address. Set the router's operation mode to access point, or set it up for the internet as
below, where its LAN is on the field's own addresses and hides nothing.

### Internet for the field

The venue's internet can reach this computer, the phones and tablets on the field Wi-Fi, and any port chosen on the
Network tab, switched on and off from the **Internet** tile on the Field tab. The tile's **Set it up** (later
**Guide and test**) opens the guide, described below; Setup → Internet has the address and the ports.

- **The switch.** The venue's cable goes into port 23 and the Wi-Fi router's WAN port into port 22, both in VLAN 900
  (the internet VLAN) and in nothing else, in every mode: the modes' VLAN steps and checks keep them there. On the
  1700 that is three clicks on its VLAN pages; the steps list them. A port given "The venue's internet" on the
  Network tab joins VLAN 900 too: a guest laptop there gets the venue's network and nothing on the field.
- **The Wi-Fi router** (a TP-Link Archer: C54 or C80) goes into router mode, with its WAN on Dynamic IP and its LAN set to
  `10.0.100.9`/24, on the field's own addresses, so phones keep their `10.0.100.1xx` addresses and reach Galaxia as
  before. Its DHCP hands out itself as the gateway and this computer (`10.0.100.5`) as the only DNS server.
- **This computer** gets the internet from the router while it is on, through two half-routes (`0.0.0.0/1`,
  `128.0.0.0/1`) on the field adapter, while `10.0.0.0/8` stays pinned to the field radio, as the driver stations'
  networks need. The field address is never touched. The half-routes are gone after a restart; the app puts them back
  when it starts if the internet was on, unless a match is running.
- **Phones and tablets** ask this computer for names, and it passes the lookups to the router only while the
  internet is on, and only for those allowed: all of them when Setup → Internet ticks it, and each one can be
  allowed or kept off on the Network tab. Off stops names, which stops browsing and apps; an app that uses a bare IP
  address still gets through the router, so unplug the router's WAN cable for a hard off.
- **Robots and driver stations** are on the station VLANs, whose gateway is the field radio, and never reach the
  router. In normal mode every station port is on the field network, so give driver stations static addresses there.
- **During a match** the internet can be turned off but not on.

Windows cannot share this computer's own internet onto the field network safely: its Internet Connection Sharing
takes over the field adapter's address and starts a DHCP server on the field network. That is why the router does it.

#### The guide

The guide is one list, in the order the internet is connected, and it looks again by itself every five seconds: a
cable going in or a page saved on the router turns its line green without a click. The first line that is not right
is marked **Do this next** and says what to do; lines that depend on it say **Later**. It changes nothing but what its
buttons say.

1. **This app's settings.** *Use the usual setup* saves the router at `10.0.100.9` with ports 22 and 23, and sets the
   switch straight away.
2. **The switch's two ports kept apart.** Read over SNMP. *Set up the switch* has the app put them in VLAN 900 alone.
   If the school's cable is linked before that, the line says to unplug it: until then the two networks are joined.
3. **The school's cable** and 4. **the router's WAN port**: each port's link, how many of the school's devices the
   switch hears on the cable, and the router's WAN MAC address as the switch learned it.
5. **The Wi-Fi router's address**, with the router's pages to set (written for TP-Link's Archers).
6. **The school's internet at the router**: whether the router looks names up. When it does not, the steps tell the
   cases apart: access point mode, a socket the switch hears nothing from (closed or dead), a network that is there
   but gives the router no address (it wants the router registered), a fixed address, a login.
7. **This computer's internet**, with *Turn the internet on*. Once on: a school login page is found by where the
   network sends a plain page, with a button to open it (a page at a `10.x` address opens only from a phone on the
   Wi-Fi, since this computer sends `10.0.0.0/8` to the field radio); a secure page says whether the school's filter
   opens https or this computer's clock is wrong; and the second router on the way says where the school's network is.
8. **Phones and tablets**: whether the router hands this computer out as their DNS server. Some Archer C80 firmware
   forgets that setting on a restart, which leaves phones with the internet whatever the app says; the line says so.
9. **Driver stations' networks** and 10. **the field network**: still on the field radio, as before.

**A note for the school's IT**, under the list, says what will be plugged into their socket and what it needs, with
the router's MAC address filled in, to copy into an email.

What a school's network can do, and what answers it:

| The school's network | What happens | What to do |
|---|---|---|
| Socket not connected | No link, or link and nothing heard | Another socket; ask IT to turn it on |
| Only registered devices (MAC list, 802.1X) | Link, devices heard, no address for the router | Send IT the note |
| Fixed addresses | The same | Static IP on the router's Internet page |
| Login page | Router has an address, pages go to the login | Log in once from a phone on galaxia-devices |
| One device per socket | Fine: the school sees the router only | Do not give other ports "The venue's internet" |
| Filter that opens https | Plain pages work, secure ones fail | Ask IT to leave the router unfiltered |
| Uses `10.x` addresses | Internet works | School-internal pages open from a phone only |
| Uses `10.0.100.x` itself | The router moves its own LAN away | The field's addresses have to change |

A profile saved before port 9 was added gets it the next time the app starts, unless another role already uses
port 9; change the port on Setup if it should be another.

## Connections

The Field tab's **Connections** panel lists everything the field is reaching, and anything it is still trying to
reach, with what it is waiting for:

| | Checked by | Every |
|---|---|---|
| **Field radio** | this app asks it, at every mode's radio address | 3 s |
| **Switch** (ProCurve 1700) | this app asks it over SNMP; other drivers only reach it during a mode change | 10 s |
| **Galaxia FMS** | this app asks it; "not needed" in a mode that stops it | 3 s |
| **Each robot** in a station | Galaxia, through its driver station, in three steps: the driver station connects to Galaxia, the robot's radio links to the field radio, the robot's code answers the driver station | 1 s |
| **The robot** in normal mode | the field radio: whether the robot's radio has linked to it | 3 s |
| **Field devices Wi-Fi** (the access point on the `devices` port, a TP-Link Archer C54 by default) | this app, by that switch port's link, read over SNMP; unknown with a switch it cannot read | 10 s |
| **Each field device** Galaxia has approved | Galaxia, which waits for the device to connect | 3 s |

Each one is **connected**, **trying to connect** (it has not answered since it was wanted), **connection lost** (it
answered before and stopped; the app keeps trying), or **not needed now**. The row says for how long, how many of
this app's tries failed in a row, and why the last one did ("192.168.69.1: no answer"). For a robot, the step it
is stuck on spins and the steps after it wait. The radio and Galaxia tiles show the same while they do not answer,
and on the **Network** tab anything still being reached has a dashed, turning ring, its radio link moves, and its
panel shows the steps.

## Health over the event

The **Health** tab keeps the field hardware's record over the whole event, so that after a day of matches you can
see what let the field down and when:

- For each thing in **Connections** (radio, switch, Galaxia, the field devices' Wi-Fi, each robot and each field
  device): a timeline from the start of the event (green connected, amber trying, red lost, grey not needed,
  striped while the field app was not running), its **uptime** (time connected over the time it was needed, so a
  mode that does not use Galaxia does not count against it), how often it **dropped** (connected, then lost), and
  how many checks **failed**. Click a row for each reason it was not connected, how many times, and when last.
- **Switch ports** (ProCurve 1700 over SNMP, and the simulated switch): each port's link now, how often its cable
  lost its link, and the errors the switch counted on it since the event started (`ifInErrors`, `ifOutErrors`).
  Rising errors on one port usually mean a bad cable or connector. The switch's uptime shows too, and a restart is
  logged.
- **Cameras** (only while Galaxia runs, as the app reads them from it): the camera program on the driver station PC,
  and each camera, with the reason when one is off. The network map shows them too.
- **What happened**: every change, newest first; "Problems only" leaves the drops and failures.

The record is kept in `galaxia-field-health.json` beside the profile (`galaxia-field-simulated-health.json` for the
simulated field) and survives closing and starting the app. **Start a new event** clears it; **Download report**
saves it as a CSV file first. In the simulated field the goal sensor comes and goes every minute and a half, and
port 14 picks up errors, so there is something to see.

## Network map and access

The **Network** tab draws everything on the field network, live: this computer, the switch with each port's link
and VLAN, the field radio and the robots linked to it, the driver stations, the field devices' Wi-Fi and what is on
it (ESP32s, Raspberry Pis, phones), and any other computer. Cables are coloured by the network the port is on (the
field network, a red or blue station, the trunk to the radio, isolated). Moving dots show data travelling, along the
cables it really takes: a driver station's packets to the FMS go up to the field radio, which routes them, and back
down to this computer's port. The chips above the map hide or show each kind of traffic; clicking something shows
only its traffic.

Where it comes from: the switch's port status and MAC address table (`show interfaces brief`, `show mac-address`,
read-only, about every five seconds while the tab is open), this computer's ARP table (which address each MAC
address has), and Galaxia's `/setup/field/clients` (driver stations, field devices and which pages each computer has
open). A switch set up by hand cannot be read, so the map then shows computers without their port; choose the
ProCurve driver on Setup to see ports.

What the switch hears on the internet's two ports (Setup → Internet: the venue's cable and the Wi-Fi router's WAN,
23 and 22 unless changed) is the venue's own network, often a hundred school computers. The map and its counts leave
it out; the two ports still show their link.

Click a port, or a device, to choose what it may do. Quick choices fill in common ones (scoring table, referee,
audience or pit screen, field crew, team pit laptop, guest).

| | Choices | Done by |
|---|---|---|
| **Reaches** (ports without a role only) | as the mode sets it; the field network; a station's robot (it joins that station's VLAN, so it sees that robot, and the FMS through the radio, like the driver station); a team's robot wherever it plays (the app moves the port when a match puts the team in another station); isolated (a VLAN of its own, `999`); switched off | the switch |
| **In Galaxia** | logs in as usual; kept out; signed in as audience (read only), referee, scorer or admin without a password | Galaxia, by address |
| **In this app** | watch; kept out; control the field (change modes, undo, timer) without the field key | this app, by address |
| **Shared folder** | no access; read; read and write (a device can also be kept out where its port lets it in) | the firewall, by address, and two Windows accounts |

A device's own rule (by MAC address) wins over its port's, which is what a phone on the devices' Wi-Fi needs: the
whole Wi-Fi is one port. Galaxia and this app follow a rule as soon as it is saved: the app works out each
computer's address and sends Galaxia the list (`PUT /setup/field/access`, kept in memory and sent again when it
changes or Galaxia restarts). The network part changes the switch, so it waits for **Apply to switch**, which sets
the current mode's VLANs again with the rules in them (on a switch set up by hand, it shows the commands to type). A
mode change includes the rules too. A port that follows a team moves by itself when a team changes station, on a
switch the app can reach.

The roles' ports (stations, radio, this computer, devices) keep the network their modes give them; they can still
get Galaxia and app rules. This computer can never be kept out or given a role. An address is only as trustworthy
as the port it comes from: anyone plugged into a port with a role gets that role.

### The shared folder

**Shared folder** at the top of the Network tab shares a folder on this computer (default `C:\Galaxia shared`, name
`Galaxia`) as a Windows network folder, opened from other computers as `\\10.0.100.5\Galaxia` (File Explorer's
address bar, or Map network drive). Who may open it is chosen on the map like the other rules: each port or device
gets no access, read, or read and write; a device's own rule wins over its port's, so the devices' Wi-Fi port can let
everything on it read while one phone is kept out.

Windows cannot tie a share to an address, so two locks do it. The firewall lets the file-sharing port (TCP 445) in
only from the addresses allowed (rule "Galaxia FMS (shared folder)"), kept up to date from the map as addresses change;
Windows' own "File and Printer Sharing (SMB-In)" rules are turned off, since they let the whole network in. Read or
write comes from the account a device signs in with: `galaxia-read` may read, `galaxia-write` may also add, change and
delete. The app makes both accounts (hidden from the sign-in screen, passwords made by the app and shown in the panel,
**New passwords** replaces them) and gives them the folder. A device let in to read could write only if it were given
the write account's password. **Stop sharing** takes the share and the firewall rule away and turns the accounts
off; the folder and its files stay. It needs the field app running as administrator.

### Reach the robot

In normal mode the robot is at `10.TE.AM.2`, and Galaxia's Robot page, its recordings and the Programming page read it from
this computer. For that this computer needs an address there too. Press **Reach the robot**, on the Field tab under **This
computer** or at the top of the Network tab. It says whether the robot answers. **Leave the robot's network** takes the
address off.

- The address is `10.TE.AM.250`, or 251 to 253 when another computer has it. Do not give those to anything by hand.
- It works in normal mode, with the team number on the Radio tab, and not while a match runs in Galaxia. In FMS mode the team's
  network is behind the field radio, and with this address the computer would look for the team's driver station in the wrong place.
- So it goes by itself: as the first step of a change to an FMS mode, when the field turns out to be in one, when the team number
  changes, and when this app closes. Nothing puts it back by itself.
- What the page shows is read from the network adapter, so it is right after a crash or a restart too. Windows forgets the address
  when the computer restarts.
- An address on the robot's network that somebody typed is shown as well. Closing the app leaves it, a change to an FMS mode takes it
  off for good, and in an FMS mode it is listed on the Field tab with **Take it off**.
- Nobody comes in at that address: Galaxia and this app refuse what arrives there, since a rule that keeps a device out goes by
  its address on the field network. Use `10.0.100.5`. Galaxia is told by this app, so it knows some seconds after a start.
- Only this computer's own window has the button. The code is `fieldctl/robotaddress.go`.

### Who can reach the robot

In normal mode every device on the field network can reach the robot: drive it, deploy code to it, open its pages.
**Who can reach the robot** at the top of the Network tab limits that to devices you choose. It shows the ones on the
list and the ones nearby; **Allow** and **Remove** move a device between them, and **Switch the list on** puts it in
force. The robot itself holds the list, by MAC address, in its firewall, so it also holds after a restart and while
this app is closed (see [Who can reach the robot](https://github.com/Galaxia5987/galaxia-fms/blob/main/mock-systemcore/README.md#who-can-reach-the-robot)).

- A computer that was let in to work on the robot ([joining.md](joining.md)) is put on the list by itself, and taken off with it.
- A device's own panel (click it on the map) has the same choice under **The robot**, for that device alone.
- It needs the robot on, the field in normal mode, and your team number on the Radio tab. The robot is a SystemCore
  image; the first time, **Set the robot up** puts the program that keeps the list on it, over SSH.
- This computer goes on the list by itself as `Field-PC` and stays there, since the app changes the list through it.
- Switching on is a trial: the app makes a new connection to the robot through the list, and only when that works does
  the robot keep the list on. Otherwise it is off again within a minute.
- The robot has to see each device's own MAC address. The app compares the address the robot sees for this computer with
  its real one, and does not switch the list on when the radios hide it. In FMS mode they always do.
- A device let in by signing in ([access.md](access.md)) comes through this computer, so it gets in with the list on
  too, without a place on it. That way opens the robot's pages and code deploy, never driving.
- A removed device is cut off at once, also one that is driving. A USB cable to the robot always works.

The app signs in as `systemcore` with the image's own password, and asks for the password if that was changed. The
login and the robot's host key are kept under `robot_login` in `galaxia-field.yaml`, beside the switch's and the radio's
passwords, so do not share that file's folder. An older field app drops them when it saves the profile; the list on the
robot stays as it is. Only this computer's own window
can open the panel.

## A mock SystemCore as the robot

A Raspberry Pi 5 with the FIRST SystemCore image stands in for a SystemCore in every mode once it has the kit in
[mock-systemcore/](https://github.com/Galaxia5987/galaxia-fms/blob/main/mock-systemcore/README.md): it answers at 10.TE.AM.2 behind the robot radio and reports a
battery voltage through its Driver Station, so the field, the FMS and both apps need no setting for it. When a
linked robot's Driver Station reports 0 V, Galaxia reads the voltage from the robot itself (`/sys/battery` on port
6810), which covers a mock SystemCore whose Driver Station link does not pass it on.

## Trying it without the field

`galaxia-field.exe -simulate` runs against a pretend field (its own profile, `galaxia-field-simulated.yaml`): the
radio takes a few seconds to "flash" and comes back on the other firmware, and the switch answers like a ProCurve.
Nothing on the network is touched. Its beacon says it is simulated, and driver station apps on other computers
ignore it, so trying the app on a laptop on the field network never draws the real driver stations to it (one on
the same computer finds it as usual). The driver station app runs on any computer; away from Windows its screens are
pretend.

To see what the Field tab says when something is wrong, add `-simulate-fault` with `cable`, `adapter`, `address`,
`other-network`, `switch-address`, `vlans`, `radio`, `second-app` or
`other-vlan`. The buttons put the pretend field right.

Closing the field app's window leaves the app running. Started again in the other way (with `-simulate` while the
real field app runs, or without it while the simulated one runs), it asks whether to close the running one and
start the one asked for; started the same way, it only brings up the running one's window.

To try the whole set on one computer, double-click `start-simulation.bat` beside the .exe files (it is in the
Windows zip), or start them yourself: `galaxia-fms.exe -dev -db simulation.db` (then http://localhost:8080),
`galaxia-field.exe -simulate` and `galaxia-ds.exe`. In PowerShell, start each with `.\` in front. The simulated
field app talks to a pretend Galaxia FMS of its own, not to the one on port 8080, so its robots and driver
stations are pretend too: whether your Driver Station linked shows on Match Play at http://localhost:8080.

With `galaxia-camera.exe` and `ffmpeg.exe` in the same folder, it also starts three simulated field cameras, with their
page at http://localhost:8791, and with `galaxia-stream.exe` the stream program. To see the whole chain: on Match
Play press **Load test match**, bypass the stations, press **Start match**, call a foul on the referee panel, and
after the match open **Run, Cameras** for its recording. Start in the simulated field app's practice timer records
too. The recordings are in `simulation-cameras\recordings`. Do not start it on the driver station PC while the
camera program runs there: both need the same port.

The driver station (FRC or FIRST) looks for the FMS at 10.0.100.5 and nowhere else, so on a computer without that
address it never links and Match Play shows its DS box grey. `start-simulation.bat` runs `simulation-address.ps1`,
which adds 10.0.100.5 to the adapter the computer reaches the internet through (Windows asks for administrator
once). `start-simulation.bat no-address` starts everything without it. The address lasts until Windows restarts and is never used for the computer's own traffic;
`simulation-address.ps1 -Remove` takes it off sooner, and it should be off before this computer joins the real field
network, where the FMS computer has it. With no robot, Rad and Rbt stay red and grey.

## Ports

| Port | What |
|------|------|
| 8770 (TCP) | the field app's page and API |
| 8771 (UDP) | the field app's beacon |
| 8775 (TCP, this computer only) | the page of Galaxia Join, on a computer that has it |
| 8780 (TCP, this computer only) | the driver station app's page |

The first time the field app starts, Windows asks whether to let it through the firewall, and the driver station app
the same on its computer (it listens for the beacon). Allow both on public networks as well as private ones: a field
network has no internet, so Windows usually counts it as public, and an app allowed on private networks only is
blocked there (the field app cannot be reached, or the driver station app never hears the beacon). To change it
later: Windows Security → Firewall & network protection → Allow an app through firewall.
