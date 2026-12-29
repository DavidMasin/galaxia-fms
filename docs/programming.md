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

**In Java and Kotlin** copy [Field.java](../sdk/robot/java/galaxia/Field.java) into the robot project as
`src/main/java/galaxia/Field.java`, also when the project is in Kotlin. Nothing in it has to be changed. **In Python** put
[galaxia_field.py](../sdk/robot/python/galaxia_field.py) beside `robot.py`. The names, such as `goal/beam`, stand on the page.

```java
private final Field.Sensor beam = Field.sensor("goal/beam");
private final Field.Counter goals = beam.counter();   // Counts also what passes between two loops.

goals.reset();
Field.mark("shot");                                   // A moment for a stopwatch and for the recording.
// ... two seconds later ...
Field.lamp("goal/strip").show(goals.get() > 0 ? "green" : "blink red");
double flight = Field.stopwatch("shot-to-goal").last(0);
```

[sdk/robot](../sdk/robot/) lists all of it, for Python too, and has the file that tells the field which code is on the robot.
Two examples: a [shot counter](../examples/robot-shot-counter/) and a [cycle timer](../examples/robot-cycle-timer/).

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
