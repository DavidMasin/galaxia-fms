---
title: The field for the programmers
description: The Programming page - the field's sensors and lamps for people who write robot code, measurements without code, and the NetworkTables topics.
---

# The field for the programmers

This page is for the people who write robot code, and for whoever sets the field up for them. It describes **Run → Programming**.

> [!NOTE]
> **Tried in simulation only.** This has not run with a real board or a real robot yet.
> [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

Most evenings nobody plays a match: people write robot code and try it. **Run → Programming** (`/programming`) lets the
field's devices ([devices.md](devices.md)) work for them, on a computer or a phone, with no match and no schedule.

**Nothing on this page stops a robot.** The driver's Driver Station does. The page moves nothing either: gates and other
moving parts keep their buttons on **Run → Field control** and their rules ([automation.md](automation.md#moving-parts)),
and every stop works as always.

![The Programming page: two measurements, two sensors with their counts, and a light strip that robot code may switch](images/robot/programming-page.jpg)

**Lamp or motor?** Galaxia cannot tell what hangs on an output of the type relay, digital or pwm. It stays off here, for a
hand and for robot code, until somebody who may set up devices ticks **It is a lamp or the like. Nothing on it moves.** Mark
a motor under Setup → Automation instead. The tick belongs to the device: a replacement and a field moved to another computer
are asked again.

## What you can do

- **See a sensor work.** Every sensor of every device that was let in, live, with how often it came on and for how long.
  **Set the counts to zero** before a try.
- **Measure the robot** without code, and see whether a change made it faster: [Measurements](#measurements).
- **Look at two things at once.** *Side by side* draws a sensor above any value of the robot, on one time line, for the last
  20 seconds. The robot's own values are those of [the Robot page](robot-data.md).
- **Find it again later.** While the robot is recorded, everything a sensor sees and every measurement is in its recording
  and in the .wpilog, at the moment it happened, as `/Field/<device>/<channel>` and `/Field/measurement/<name>`.
- **Switch lamps, LEDs, displays and sounds** by hand. **As usual** gives one back. It also goes back by itself: 20 seconds
  after the last such page is closed, before a match, and after 30 minutes.
- **Share with the robot.** Robot code then reads the sensors, and may switch the lights you tick with **Robot code may
  switch it**.

No device yet? Setup → Devices → Virtual devices makes one inside Galaxia to try all of it.

Watching is for everybody who may watch the field. Changing anything takes the permission to set up devices or to put code
on the robot ([accounts.md](accounts.md)); a team account has neither by itself.

## Measurements

**Add a measurement** asks what to measure:

| What | It gives | Example |
|------|----------|---------|
| Time from one moment to another | Seconds | From the robot being enabled to the beam at the goal |
| How often something happens in a time | Times | Balls in the 30 seconds after teleop starts |
| Speed between two sensors | Metres per second | Two beams, half a metre apart |
| Lamp test | Seconds, again and again | A lamp goes on, the driver drives, a beam answers |

A moment is a sensor that turns on or off, a counter that counts, the robot being enabled or disabled, autonomous or teleop
starting, or a mark that robot code sets. The same moment twice times laps. A time that is started again before its end goes
from the later start; a count goes on to its end.

### Did my change make it faster?

Every result is kept with the code that the robot says it runs, and with the words under **What do you try now?** Change the
words when you change a number without new code, such as `kP 0.2`. Results with the same code and the same words make one
group. Without a robot, or when its program says nothing of its code, only the words tell them apart
([how a program says it](robot-data.md)). Code with changes that were not committed counts as new with each build.

The newest group is compared with the one before it once **each has 5 results**. It says *faster* or *slower* only when chance
alone would give such a difference in less than one of twenty comparisons (Welch's t-test), and *too close to tell* otherwise.
What it cannot know is what else changed: the battery, the driver, the floor. A try without an answer is counted beside the
group and is not part of the average, so look at both.

**Results** opens a page with every group and every result, a link to the robot's recording of each, and a table to download.
**Leave it out** takes a result that went wrong out of the average, and can be undone.

### Lamp test

A lamp, a light, a display or a sound goes on after a pause, Galaxia waits for the sensor, and does so as often as you choose.
The pause is up to a third longer or shorter, so that nobody starts early. **It starts nothing on the robot:** the driver, or
robot code that somebody enabled, reacts to it.

- It switches only what you may switch by hand on this page, by the same rule: never a moving part, and a relay, digital or pwm
  output only after somebody said that nothing on it moves.
- It ends by itself, and the lamp goes back, when a match begins or a qualification or playoff match is loaded, at a stop of the
  field and when all outputs are turned off, when the lamp or the sensor loses its connection, and 20 seconds after the last
  Programming page is closed. When Galaxia itself closes, the board turns the lamp off as it does for every output.

### How exact

Behind every result stands how far off it may be, such as `1.25 ± 0.05 s`. For one event:

| Where the moment comes from | May be off by |
|-----------------------------|---------------|
| A device over Wi-Fi or the network, which does not say when (all boards of today) | up to 50 ms late |
| A device on a USB cable, which does not say when | up to 25 ms late |
| A device that sends the time with the event (`ts`), with its clock set | 10 ms |
| A mark, or being enabled, from robot code | 10 ms, and the robot's loop of 20 ms beside it |
| A virtual device | 2 ms |

These are estimates: Wi-Fi mostly takes a few milliseconds, and a board waits 20 ms for a contact to settle. They were not
measured on a field. Two sensors of the same kind are late alike, so the time between them is mostly better than it says. A
speed is refused when the time between the sensors is not at least twice what the field can see: put them further apart.
In robot code, the NetworkTables timestamp of a sensor's value is when it happened, not when it arrived.

### What is kept

The newest 500 results of each measurement, also after a restart. They stay on this computer and are not in the backup. A
measurement gives at most 60 results a minute. Changing what a measurement measures deletes its results, after asking; its name
and its limits can change without that. Results are seen by who may change things here and by who may see the robot; others who
may watch the field see its sensors and lights only.

## Robot code

**Share with the robot** connects Galaxia to the robot's NetworkTables. It is the robot of [the Robot page](robot-data.md): its team,
or the address that somebody typed there. The computer with Galaxia must reach the robot. The switch stays on over a restart, and
Galaxia connects again by itself after every deploy.

Robot code reads the sensors and asks for the lamps with a small library for Java, Kotlin and Python:
[The field in your robot code](robot/field-in-code.md) goes through it step by step.

### At home, without the field

`tools/pretend-field` stands in for the field beside the WPILib simulator, and has a page where a click lets something pass a
sensor: [how to use it](robot/field-in-code.md#at-home-without-the-field).

### The topics

AdvantageScope, Elastic and the robot's own log show the same values, since they are plain NetworkTables topics:

| Topic | Type | What |
|-------|------|------|
| `/Galaxia/Field/<device>/<channel>` | boolean, double or string | A sensor's value |
| `/Galaxia/Field/<device>/Online` | boolean | The device is connected |
| `/Galaxia/Count/<device>/<channel>` | int | How often a switch came on since Galaxia started. **Set the counts to zero** does not touch it |
| `/Galaxia/Stopwatch/<id>` | double | The last run of a time, in seconds |
| `/Galaxia/Measure/<id>` | double | The last result of a measurement: seconds, times or metres per second |
| `/Galaxia/Stopped`, `/Galaxia/StopReason` | boolean, string | A stop of the field is pressed. News, not a safety |
| `/Galaxia/Heartbeat` | int | Goes up twice a second |
| `/Galaxia/Problem` | string | Why the last thing asked for was not done |
| `/Galaxia/Ask/<device>/<channel>` | what fits | **From robot code:** what an output shows. An empty text gives it back |
| `/Galaxia/Mark/<name>` | boolean | **From robot code:** a moment for a measurement |
| `/Galaxia/Uses/<device>/<channel>` | string | **From robot code:** it uses this: `switch`, `count`, `number`, `text`, `lamp` or `sound`. The page says when the field has no such thing |
| `/Galaxia/Code/<fact>` | string | **From robot code:** what it is, such as `GitSHA`, `GitBranch`, `GitDirty` and `BuildDate` |

What to ask for:

| Output | Value |
|--------|-------|
| Lamp, relay | `true` or `false` |
| Level | 0 to 1 |
| Display | A text or a number |
| Sound | Its name, such as `"buzzer"` |
| LEDs | Words: `"green"`, `"blink red 200"` (ms), `"chase #112233 blue"`, `"pulse blue"`, `"rainbow"`, `"progress green 0.5"`, `"off"` |

## Logging with DogLog

What the robot's program logs is what you can look at later, on the Robot page, beside a film and in DogLog Studio.
[Log with DogLog on the robot](robot/doglog.md) has the lines, where the values go, and what each line costs.

## Rules

- What the robot says of its code and its marks can be written by every computer that reaches its NetworkTables. It names
  results and lands in recordings, and nothing moves or opens by it.
- `/Galaxia/Ask` is not a secret of robot code: every computer that reaches the robot's NetworkTables can write it, such as a
  dashboard. It reaches only the outputs that somebody ticked.
- A moving part is never switched from here, by hand or by robot code, also when it was ticked before it was marked as
  moving. PLC outputs are not offered.
- A person's hand goes before robot code, and an automation's signal before both.
- In a match the outputs belong to the match. What was switched by hand is let go when the countdown starts; robot code gets
  its lights back afterwards.
- While a qualification or playoff match is loaded, Galaxia does not connect to the robot at all.
- When the robot goes away, what its code asked for goes off.
- The setup belongs to the field profile, and is in the backup ([backup.md](backup.md)). Counts are gone when
  Galaxia is closed; results are not.

## Next

- [The field in your robot code](robot/field-in-code.md): the same sensors and lamps from Java, Kotlin and Python
- [The Robot page](robot-data.md): what the robot itself says

## For apps and scripts

`/api/v1/bench` in [openapi.yaml](openapi.yaml). Every result is the event `bench.result` (`measurement`,
`name`, `value`, `exact`, `missed`, `at`), and every time is also `bench.run` (`stopwatch`, `name`, `seconds`, `at`), as in 1.3.0;
both also for webhooks ([webhooks.md](webhooks.md)).

The code is the package `bench`; `Manager.KeepOutput` in `device/kept_output.go` is what keeps moving parts out of it.
