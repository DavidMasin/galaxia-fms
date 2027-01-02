---
title: The Robot page
description: Run > Robot in Galaxia FMS - live values and graphs of the robot, a check before you drive, and a recording of every enable.
---

# The robot page

**Run > Robot** in Galaxia FMS is for the people who work on the robot's code. It shows what the robot says of itself
now, and it keeps a recording of every time the robot is enabled, so that a change in the code can be compared with how
it was before.

> [!NOTE]
> **Tried in simulation only.** This has not run with a real robot yet. [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

It works in normal mode and in FMS mode. It **only reads**: Galaxia has no way to write to the robot from here, so
nothing on the page can enable or stop it. In normal mode, and in FMS mode with the driver stations in control, the robot is
stopped at its own Driver Station: Enter disables, the space bar is the E-stop. In a match in FMS mode use the field's stops
([Stopping a robot](run/stops.md)).

## The first time

1. Open **Run > Robot**. With one team on the team list, that team's robot is read by itself, and otherwise the
   team that Galaxia Field has for normal mode. The page says which it was. For another one press **Settings** and enter the
   team.
2. Turn the robot on. The page says **Disabled, says the robot** when it is connected.
3. In **All values** press **Pin** beside the values you work on. They are drawn as graphs.

[A programmer's evening](robot/index.md) goes through a whole evening with this page.

If it says **Not connected** in normal mode while the robot is on, the field computer probably has no address on the robot's
network. On the field computer, open Galaxia Field and press **Reach the robot**, on the Field tab under **This computer**
([how it works](network/reach-the-robot.md)). It takes the address off by itself before FMS mode, where it would do harm.

For a robot that is not at its team's address,
or a simulated one, enter its address in **Settings**, such as `localhost` or `10.0.100.20:5810`. It has
to be on a local network; names and addresses on the internet are refused.

## What the page shows

![The Robot page with four pinned values and the list of recordings](images/robot/robot-page.jpg)

- **Enabled or disabled**, the mode and the battery, as the robot says it, a fraction of a second late. After two seconds
  without a word from the robot the page says **Not known**. Never go near a robot because of this page.
- **Code**: the Git commit and branch that run, and whether they were built with changes that were not committed. The
  program has to publish them: with [two files to copy](robot/field-in-code.md#which-code-is-on-the-robot), or under `Metadata`
  (`GitSHA`, `GitBranch`, `GitDirty` and so on), as AdvantageKit's templates do with the file that the gversion plugin makes.
- **Warnings**: WPILib's `Alert`s, and your own limits. A limit is set in **Settings**: a value, above or below a number,
  or on or off. It is for watching only and stops nothing.
- **Pinned values**: graphs of the last 30 seconds. Lists and poses are taken apart: `/Telemetry/Pose#x`, `/Telemetry/Pose#degrees`,
  `/Telemetry/Currents#0`.
- **Who has it**: a note, so that two people do not put code on the robot at once. It stops nobody, and goes after three
  hours.
- **What the program prints**: topics named `Console`, as logging libraries make them.

## Check the robot before you drive

![The check of a robot with an empty battery](images/robot/robot-check.jpg)

The strip under **Before you drive** is always live. **Check the robot** measures the link for 3 seconds, then lists every line,
the worst first, with what to do. It only looks: it cannot enable, stop or change the robot, and **that nothing is wrong does
not mean that the robot is safe to be near**.

| Line | Look at it | Wrong |
|---|---|---|
| Robot | | It does not answer |
| Robot code | Changes that were not committed, or 3 starts in 10 minutes | |
| Emergency stop | | The field holds it, or the robot says so |
| Driver Station, Joysticks | None is connected | |
| Battery, at rest | Below 12.3 V | Below 11.8 V |
| Voltage under load | Below 8 V | A brownout in the last 10 minutes |
| CAN bus | 3 errors in a minute, or 80% busy | A bus is down, or 95% busy |
| Loop time | Over 20 ms now and then | Over 20 ms more than one time in five |
| Radio link | Below 20 dB above the noise, or a slow link | Not linked |
| Delay to the robot | Over 50 ms, or late answers | Over 150 ms, or one answer in five late |
| Lost packets, in FMS mode | Over 5% | |
| Robot's clock | A minute off, or never set | |
| Robot's disk | 85% full | 95% full |
| Robot controller | 80 °C, or 90% busy | |
| The program's own warnings | Warnings and limits | Errors |

What to do about each line: [Check the robot](robot/check-the-robot.md).

What nobody tells is **not known** and never counts as well. The radio's line comes from the field's own radio, through Galaxia
Field on the same computer. The delay is the robot program's: there, through its loop, and back.

![The connection over an evening, with a weak signal for eight minutes](images/robot/robot-lag.jpg)

**Why does my robot lag?** draws the delay, the radio's signal, what the robot sends and the battery over the evening, and says what
the bad moments have in common. That is a hint of where to look and no proof. It is kept for a day.
[What each sentence means](robot/why-it-lags.md).

### What the program has to publish

**AdvantageKit** publishes all of it by itself. Any other program can use the same names, in any folder:

| Name | |
|---|---|
| `SystemStats/BatteryVoltage` | Volts |
| `SystemStats/BrownedOut`, or `SystemStats/Faults/Brownout` | true while browned out |
| `SystemStats/CANBus/Utilization` | From 0 to 1 |
| `SystemStats/CANBus/ReceiveErrorCount`, `TransmitErrorCount`, `OffCount`, `TxFullCount` | Counts |
| `SystemStats/Network/CAN0/Utilization`, `RX/Errors`, `TX/Errors` | Of one bus: percent, and counts |
| `LoggedRobot/FullCycleMS`, or `LoopMs` | The loop, in milliseconds |
| `DriverStation/Joystick0/Name` to `Joystick5` | Empty when there is none |
| `DriverStation/DSAttached` | Not needed beside WPILib's own control word |
| `SystemStats/EpochTimeMicros` | The robot's clock |
| `SystemStats/Storage/Utilization` | Percent |
| `SystemStats/CPUTempCelsius` | |

CAN errors, loop overruns and missing joysticks are also read from what the program prints, if it publishes its `Console`.

**DogLog** of 2027 publishes none of these by itself: it writes most of them into the robot's own file only. Log the ones you
want in the check, such as `DogLog.log("SystemStats/BatteryVoltage", volts)`. A SystemCore's voltage is read without that.
The check also says when a program publishes no values of its own at all.

## Recordings

A recording starts when the robot is enabled and ends three seconds after it is disabled, so autonomous and driving after
each other are one. A short touch is kept too. **Keep recording when disabled** goes on until you end it.
**Mark this moment** keeps the moment of the press; what you type comes after.

On the page of a recording:

![Two recordings laid over each other](images/robot/compare-two.jpg)

- Give it a name, a note, and **Worked** or **Did not**. It is saved while you type.
- **Compare with** lays another recording over it, from the start, from autonomous or from driving. **Compare two** in the
  list does the same for two that you tick.
- Drag over a graph to look closer. **Show all of it** goes back.
- **Download for AdvantageScope** gives a `.wpilog` file. **CSV** gives the values of the graphs as a table.
- What is shown is in the page's address, so you can send the address to somebody on the field's network.

What the field's own devices saw and did meanwhile is in the recording too, as `/Field/<device>/<channel>`, and the field's
stopwatches as `/Field/stopwatch/<name>`. A recording also knows the practice runs that went on in it and
who drove; `/robot?run=<id>` lists those of one run.

The recordings are in the folder `robot` beside the field's database. They take at most 5 GB: the oldest **without a star**
go first. Both can be changed in **Settings**. They are not part of the field's [backup](backup.md): download the ones you
want to keep elsewhere.

With the field's cameras, a recording also leads to its film (on the computer that has the film, and only there) and, once
DogLog is set up, to its run in DogLog Studio. Studio asks for a sign-in and shows the run to your DogLog team.

## The robot's own logs

DogLog, and WPILib's DataLogManager, write a log on the robot itself with everything the program logged, also what it does not
publish. Galaxia can fetch the part of each recording from it. This is off until you turn it on: **Settings → The robot's own
logs → Fetch the robot's own log of each recording → Save this and look at the robot**. It then says what it found. The page of a
recording gets **Download the robot's own log**.

- **It only reads**, over SFTP, and only when the robot said itself that it has been disabled for five seconds. It breaks off when
  the robot is enabled, and goes on later where it stopped. In a qualification or playoff match it does nothing.
- **It goes slowly**, at most half a megabyte a second and 300 MB at a time, one file after the other. A log that was not to be had
  within three days is given up.
- **The login.** Without one of yours it tries those that every robot comes with: `systemcore` with the password `systemcore`, and
  `lvuser` without a password on a roboRIO. If you changed it, enter yours. It is sent only after somebody pressed
  **Save this and look at the robot** while the robot was there. The password is kept on the FMS's computer in the user's
  private Galaxia folder, and is in no page, log or backup.
- **Another computer at the robot's address** gets no login: Galaxia remembers the robot's key from the first time. After you
  put a new image on the robot, press **Save this and look at the robot** once.
- Only files that end in `.wpilog` are read, not `.wpilogxz`. Logs written by AdvantageKit were not tried.
- Leave **Upload logs automatically** of DogLog Studio off when the recordings go to DogLog from here, or the same data is there
  twice.

## Good to know

- Values that a program does not publish cannot be shown. **DogLog** publishes them under `/Telemetry/`, also with a field
  attached; [Log with DogLog](robot/doglog.md) has the lines. Up to 2026 it used `/Robot/`, and stopped with a
  field unless its options had `withNtPublish(true)`. **AdvantageKit** needs an `NT4Publisher`.
- In a qualification or playoff match the robots are left alone, so nothing is read or recorded. Practice and test matches
  are recorded.
- One robot is read at a time.
- Pinned values are read 50 times a second, the others 10 times. That costs the robot's network
  very little, but count it in if you measure the network.

## Who may do what

| | Needs the permission |
|---|---|
| See the page, write notes, marks, pins and limits | Reach the robot |
| Choose the robot, switch recording off, delete recordings, fetch the robot's own logs | Put code on the robot |

A team's account sees only its own team's robot and recordings. The activity log says who changed what.

## For programs

`/api/v1/robot` and the routes under it ([openapi.yaml](openapi.yaml)) give everything the page shows. The events
`robot.connected`, `robot.enabled`, `robot.disabled`, `robot.alert`, `robot.limit`, `robot.check` and `robot.recording_saved`
go to [webhooks](webhooks.md) and [automations](automation.md). They are what the robot said a moment ago: never take one as
proof that a robot cannot move, and never let one move a part of the field.

## Next

- [Check the robot before you drive](robot/check-the-robot.md), every line and what to do
- [Why does my robot lag?](robot/why-it-lags.md)
- [Look at a recording again](robot/replay.md), with its film

## Try it without a robot

    go run ./tools/pretend-robot

Then enter `localhost` as the address in **Settings**. It is a program that is enabled for 20 seconds, disabled for 8, and so
on, with an arm that is tuned a little better each time. It speaks as a program with DogLog 2027 does. `-fms` attaches a
field, `-logs FOLDER` also writes the file that the robot itself would keep, and `-year 2026` makes it speak as older
programs did.
