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

**Share with the robot** connects Galaxia to the robot's NetworkTables, at the address of the only team on Setup → Teams:
`10.TE.AM.2`, or a mock SystemCore's second address `10.0.100.(80 + team mod 19)`. The computer with Galaxia must reach the
robot. The switch stays on over a restart, and Galaxia connects again by itself after every deploy.

**In Java and Kotlin** copy [Field.java](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/robot/java/galaxia/Field.java) into the robot project as
`src/main/java/galaxia/Field.java`, also when the project is in Kotlin. Nothing in it has to be changed. **In Python** put
[galaxia_field.py](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/robot/python/galaxia_field.py) beside `robot.py`. The names, such as `goal/beam`, stand on the page.

```java
private final Field.Sensor beam = Field.sensor("goal/beam");
private final Field.Counter goals = beam.counter();   // Counts also what passes between two loops.

goals.reset();
Field.mark("shot");                                   // A moment for a stopwatch and for the recording.
// ... two seconds later ...
Field.lamp("goal/strip").show(goals.get() > 0 ? "green" : "blink red");
double flight = Field.stopwatch("shot-to-goal").last(0);
```

[sdk/robot](https://github.com/Galaxia5987/galaxia-fms/tree/main/sdk/robot) lists all of it, for Python too, and has the file that tells the field which code is on the robot.
Two examples: a [shot counter](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples/robot-shot-counter) and a [cycle timer](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples/robot-cycle-timer).

- **For tests only.** At a competition there is no such thing, so the robot has to play without it. The code can stay in: without
  a field sensors read as nothing, lamps and marks do nothing, and the library neither throws nor waits.
- A sensor is late by the network and the robot's loop. It must never be the only thing that ends a movement.
- Without news from the field for 1.5 seconds every sensor reads as nothing: off, no text, or the number you give for that
  case. `Field.isConnected()` and `isOnline()` of a sensor tell that from a real "off". A counter keeps what it has counted.
- Robot code never relies on Galaxia to stop the robot. `Field.isStopPressed()` is news, and false also when nothing is heard.
- Robot code can ask for lamps, displays and sounds, and for nothing that moves. `Field.problem()` says why something was refused.

### At home, without the field

`tools/pretend-field` is a small program that stands in for the field beside the WPILib simulator:

1. Start it on the computer with the simulator: `go run ./tools/pretend-field`, or its `.exe`. A page opens.
2. Start **Simulate Robot Code** in WPILib. The page connects by itself.
3. The sensors that the code reads appear on the page. Click one to let something pass. Lamps, sounds and marks of the code show
   below.

![The page of the pretend field](images/pretend-field.jpg)

A sensor can come on by itself some time after a mark, only some of the times, so that a shooter test runs without a hand.
**Try without a field** shows what the code does at a competition. Sensors and stopwatches are kept for the next time;
`-file pretend-field.json` in the robot project shares them with the team.

It connects only to a program on the same computer: a real robot must not take clicks for the field's sensors.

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

What the robot's program logs is what you can look at later: on [the Robot page](robot-data.md), beside a film, and in DogLog
Studio. A program that logs nothing leaves a recording that says when the robot was enabled and little else. This part is for
Java, with WPILib 2027 and [DogLog](https://doglog.dev) 2027.2 or newer. All of it is in a project that builds,
[examples/robot-doglog](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples/robot-doglog).

### The lines

1. In WPILib's VS Code: **WPILib: Manage Vendor Libraries → Install new libraries (online)**, `https://doglog.dev/vendordep.json`.
2. Copy [Field.java](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/robot/java/galaxia/Field.java) and [galaxia-build.gradle](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/robot/java/galaxia-build.gradle) into the
   project ([how](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/robot/README.md#which-code-is-on-the-robot)). They say which code is on the robot; DogLog does not.
   Leave `withNames` in the gradle file at `false`: otherwise the laptop's and its user's name are in every log, and so also where
   DogLog's runs are kept.
3. In `Robot.java`:

```java
import dev.doglog.DogLog;
import dev.doglog.DogLogOptions;
import galaxia.Field;

public Robot() {
  DogLog.setOptions(new DogLogOptions().withCaptureDs(true)); // The joysticks too.
  Field.start();                                              // Which code this is.
}

@Override
public void robotPeriodic() {
  long began = System.nanoTime();
  CommandScheduler.getInstance().run(); // If the program has commands.

  DogLog.log("SystemStats/BatteryVoltage", RobotController.getBatteryVoltage(), "volts");
  DogLog.log("SystemStats/BrownedOut", RobotController.isBrownedOut());
  DogLog.log("LoopMs", (System.nanoTime() - began) / 1e6, "ms"); // The last line.
}
```

4. In each mechanism, what it should do and what it does, side by side, with the unit:

```java
DogLog.log("Arm/Goal", goalDegrees, "degrees");
DogLog.log("Arm/Angle", angleDegrees, "degrees");
DogLog.log("Drive/Pose", pose); // Poses and other WPILib structs go in whole.
```

The names `SystemStats/BatteryVoltage`, `SystemStats/BrownedOut` and `LoopMs` are the ones that
[the check of the robot](robot-data.md#what-the-program-has-to-publish) looks for. `LoopMs` in the example is the time of
`robotPeriodic` alone, which is where commands run; what stands in `teleopPeriodic` is not in it.

5. At the start of autonomous, its name. Later you can find all the runs of the same one:

```java
DogLog.log("Auto", autonomousCommand.getName()); // In autonomousInit, before it is scheduled.
```

### See that it works

1. Turn the robot on and open **Run → Robot**. Under **All values**, search for `Telemetry`. Your names are there, such as
   `/Telemetry/Arm/Angle`.
2. Under **Before you drive**, **Check the robot** says **The program's own values** when the program publishes none.
3. Enable the robot for a few seconds. A recording appears in the list, with your values and the code's version.

### Where the values go

`DogLog.log("Arm/Angle", ...)` goes two ways:

| Way | Name | What gets there |
|-----|------|-----------------|
| Over the network, for Galaxia, AdvantageScope and DogLog Studio live | `/Telemetry/Arm/Angle` | Up to 50 values a second of a pinned value, 10 of the others |
| Into the robot's own file | `NT:/Telemetry/Arm/Angle` | Every change, also when the radio is away |

**With a field attached both go on.** DogLog up to 2026 went silent on the network then, unless it had `withNtPublish(true)`. That
option is gone since 2027.0; a line with it no longer compiles and can be deleted. DogLog 2027.0 and 2027.1 used `/Robot/` in
place of `/Telemetry/`.

**Tunable values are what a field does change.** While the robot is attached to a field, `DogLog.tunable(...)` gives the number from the
code and ignores what you type in a dashboard. Galaxia's FMS mode is such a field, and normal mode is not. To tune in FMS mode
too, add `.withNtTunables(true)` to the options, and take it out before a competition.

**The file** is in `/home/systemcore/logs`, or in `/u/logs` when a USB drive is in the robot. There is one for each start of the
program, not one for each enable. It is called `WPILIB_TBD_...` until a Driver Station has been connected for a second, and is then named by date and
time in UTC, with the event and match behind it when an FMS says them. A `TBD` file is deleted at the next start of the
program. When less than 200 MB are free, a starting program deletes the oldest files that are not of matches and keeps at least ten.

**Do not also turn on Upload logs automatically in DogLog Studio** (Cloud → Linked robots) when Galaxia sends the recordings to DogLog. Every
log would be there twice, once as the whole evening's file. Studio's way also leaves the storage's credentials on the robot.

### What each line costs

| Line | On by itself | What it adds | What it costs |
|------|--------------|--------------|---------------|
| `DogLog.log` of a number | | | 15 bytes in the file for each change (measured). One that changes in every loop makes 2.7 MB an hour. One that stands still costs nothing in the file |
| `withCaptureDs(true)` | no | Every joystick and button, in the file only, and the enabled state once more | About 30 bytes for each change of a stick, up to 5.5 MB an hour for a gamepad in use (reckoned) |
| `withLogExtras(true)` | yes | What the SystemCore says of itself, in the file only; whether the radio answers | One request to the robot's radio about every 6 seconds. How much the SystemCore's own values take in the file is not known: nobody has measured it on one |
| `withCaptureConsole(true)` | yes | What the program prints, in the file only | What you print |
| `DogLog.setPdh(new PowerDistribution())` | no | The current of every channel, 50 times a second | With 24 channels about 36 MB an hour (reckoned), the most of all. Use it when you look for what draws the battery down |
| `withNtTunables(true)` | only without a field | Tuning in FMS mode | Nothing, but at a competition a dashboard could change the robot |

A call takes well under a thousandth of a millisecond on a PC. On a SystemCore it was not measured: watch `LoopMs` when you
add much. Forty values that change in every loop make about 110 MB an hour.

### Is the film in step with the log?

Galaxia lines them up by itself. To see for yourself, something has to happen that both a camera and the log know:

- **Without any parts:** the Robot Signal Light goes from steady to blinking when the robot is enabled. In the log that is the
  moment `/DriverStation/ControlWord` changes.
- **Better, a light strip on the robot:** [Moment.java](https://github.com/Galaxia5987/galaxia-fms/blob/main/examples/robot-doglog/src/main/java/frc/robot/Moment.java) flashes it white for a third of a
  second at each enable and when the driver presses Start, and logs `Moment/Light` in the same loop. The light must come on in the
  picture where the value turns true, or one or two pictures after it.

Nothing moves for this, so it needs no room around the robot.

### Without a robot

`go run ./tools/pretend-robot -logs robot-logs` says over the network what such a program says, enables itself again and
again, and writes the robot's own file into the folder `robot-logs`. `-fms` attaches a field, `-match DEMO_P3` a match, and
`-year 2026` makes it speak as programs up to 2026 did.

*Run with DogLog 2027.6.0 and WPILib 2027.1-1.0-beta in WPILib's simulation, with a field attached. The folders, the deleting and what is only in
the file on a real robot were read in their sources. Nothing of this was tried on a real SystemCore yet.*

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

## For apps and scripts

`/api/v1/bench` in [openapi.yaml](openapi.yaml). Every result is the event `bench.result` (`measurement`,
`name`, `value`, `exact`, `missed`, `at`), and every time is also `bench.run` (`stopwatch`, `name`, `seconds`, `at`), as in 1.3.0;
both also for webhooks ([webhooks.md](webhooks.md)).

The code is the package `bench`; `Manager.KeepOutput` in `device/kept_output.go` is what keeps moving parts out of it.
