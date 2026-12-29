# The field for the programmers

Most evenings nobody plays a match: people write robot code and try it. **Run → Programming** (`/programming`) lets the
field's devices ([devices.md](devices.md)) work for them, on a computer or a phone, with no match and no schedule.

**Nothing on this page stops a robot.** The driver's Driver Station does. The page moves nothing either: gates and other
moving parts keep their buttons on **Run → Field control** and their rules ([automation.md](automation.md#moving-parts)),
and every stop works as always.

![The Programming page](images/programming.jpg)

**Lamp or motor?** Galaxia cannot tell what hangs on an output of the type relay, digital or pwm. It stays off here, for a
hand and for robot code, until somebody who may set up devices ticks **It is a lamp or the like. Nothing on it moves.** Mark
a motor under Setup → Automation instead. The tick belongs to the device: a replacement and a field moved to another computer
are asked again.

## What you can do

- **See a sensor work.** Every sensor of every device that was let in, live, with how often it came on and for how long.
  **Set the counts to zero** before a try.
- **Time the robot.** A stopwatch goes from one moment to another: a sensor that turns on or off, a counter that counts,
  the robot being enabled, or a mark that robot code sets. The same moment twice times laps. It shows the last run, the
  best, the average and the spread, which tells whether a change of the code made the robot faster or only luckier.
- **Switch lamps, LEDs, displays and sounds** by hand. **As usual** gives one back. It also goes back by itself: 20 seconds
  after the last such page is closed, before a match, and after 30 minutes.
- **Share with the robot.** Robot code then reads the sensors, and may switch the lights you tick with **Robot code may
  switch it**.

No device yet? Setup → Devices → Virtual devices makes one inside Galaxia to try all of it.

Watching is for everybody who may watch the field. Changing anything takes the permission to set up devices or to put code
on the robot ([accounts.md](accounts.md)); a team account has neither by itself.

## Robot code

**Share with the robot** connects Galaxia to the robot's NetworkTables, at the address of the only team on Setup → Teams:
`10.TE.AM.2`, or a mock SystemCore's second address `10.0.100.(80 + team mod 19)`. The computer with Galaxia must reach the
robot. The switch stays on over a restart, and Galaxia connects again by itself after every deploy.

Copy [GalaxiaField.kt](../field-devices/robot/GalaxiaField.kt) or
[GalaxiaField.java](../field-devices/robot/GalaxiaField.java) into the robot project, next to the other library code, and
change its first line to your package. The names, such as `goal/beam`, stand on the page.

```kotlin
// Did the shot go in? Compare the count before and after.
val before = GalaxiaField.count("goal/beam")
// ... shoot ...
val scored = GalaxiaField.count("goal/beam") > before

GalaxiaField.ask("goal/strip", if (GalaxiaField.isOn("goal/beam")) "green" else "blink red")
GalaxiaField.mark("shoot", shooter.isShooting) // A stopwatch can go by it.
```

- **For tests only.** At a competition there is no such thing, so the robot has to play without it.
- A sensor is late by the network and the robot's loop. It must never be the only thing that ends a movement.
- Without news from the field for 1.5 seconds every sensor reads as nothing (off, or `null` in Kotlin). Only `count` keeps
  its last value.

AdvantageScope, Elastic and the robot's own log show the same values, since they are plain NetworkTables topics:

| Topic | Type | What |
|-------|------|------|
| `/Galaxia/Field/<device>/<channel>` | boolean, double or string | A sensor's value |
| `/Galaxia/Field/<device>/Online` | boolean | The device is connected |
| `/Galaxia/Count/<device>/<channel>` | int | How often a switch came on since Galaxia started. **Set the counts to zero** does not touch it |
| `/Galaxia/Stopwatch/<id>` | double | The last run, in seconds |
| `/Galaxia/Stopped`, `/Galaxia/StopReason` | boolean, string | A stop of the field is pressed. News, not a safety |
| `/Galaxia/Heartbeat` | int | Goes up twice a second |
| `/Galaxia/Problem` | string | Why the last thing asked for was not done |
| `/Galaxia/Ask/<device>/<channel>` | what fits | **From robot code:** what an output shows. An empty text gives it back |
| `/Galaxia/Mark/<name>` | boolean | **From robot code:** a moment for a stopwatch |

What to ask for:

| Output | Value |
|--------|-------|
| Lamp, relay | `true` or `false` |
| Level | 0 to 1 |
| Display | A text or a number |
| Sound | Its name, such as `"buzzer"` |
| LEDs | Words: `"green"`, `"blink red 200"` (ms), `"chase #112233 blue"`, `"pulse blue"`, `"rainbow"`, `"progress green 0.5"`, `"off"` |

## Rules

- `/Galaxia/Ask` is not a secret of robot code: every computer that reaches the robot's NetworkTables can write it, such as a
  dashboard. It reaches only the outputs that somebody ticked.
- A moving part is never switched from here, by hand or by robot code, also when it was ticked before it was marked as
  moving. PLC outputs are not offered.
- A person's hand goes before robot code, and an automation's signal before both.
- In a match the outputs belong to the match. What was switched by hand is let go when the countdown starts; robot code gets
  its lights back afterwards.
- While a qualification or playoff match is loaded, Galaxia does not connect to the robot at all.
- When the robot goes away, what its code asked for goes off.
- The setup belongs to the field profile, and is in the backup ([backup.md](backup.md)). Runs and counts are gone when
  Galaxia is closed.

## For apps and scripts

`/api/v1/bench` in [openapi.yaml](openapi.yaml). Every run that a stopwatch measures is the event `bench.run`
(`stopwatch`, `name`, `seconds`, `at`), also for webhooks ([webhooks.md](webhooks.md)).

The code is the package `bench`; `Manager.KeepOutput` in `device/kept_output.go` is what keeps moving parts out of it.
