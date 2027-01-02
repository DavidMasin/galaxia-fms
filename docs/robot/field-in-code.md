---
title: The field in your robot code
description: Read the field's sensors and switch its lamps from robot code in Java, Kotlin or Python, and try the same code at home without a field.
---

# The field in your robot code

For programmers who want the field to tell their code something: a beam in the goal counts the shots, a light shows when the robot is ready.
One file goes into the robot project. It talks to the field over the robot's own [NetworkTables](https://galaxia5987.github.io/galaxia-fms/help/glossary/#networktables).

> [!NOTE]
> **Tried in simulation only.** This has not run with a real robot or a real sensor yet.
> [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

> [!WARNING]
> **For tests only.** At a competition there is no such field, so the robot has to play without it. A sensor of the field must never be
> the only thing that ends a movement, and robot code never relies on Galaxia to stop the robot.

## What you need

- **WPILib 2027** (`org.wpilib`) for Java and Kotlin, or **RobotPy 2027.1** for Python. A project of 2026 (`edu.wpi.first`) cannot use it.
- At the field: a field device with a sensor or a lamp that was let in. No device yet? **Setup → Devices → Virtual devices** makes one.
- At home: nothing more. [The pretend field](#at-home-without-the-field) stands in.

## 1. Copy the file

| Language | File | Goes to |
|---|---|---|
| Java, Kotlin | [Field.java](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/robot/java/galaxia/Field.java) | `src/main/java/galaxia/Field.java`, also in a Kotlin project |
| Python | [galaxia_field.py](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/robot/python/galaxia_field.py) | beside `robot.py` |

Nothing in it has to be changed.

## 2. Write the code

The names, such as `goal/beam`, are the device and its channel. They stand on **Run → Programming**.

**Java**, and the same in Kotlin:

```java
private final Field.Sensor beam = Field.sensor("goal/beam");
private final Field.Counter goals = beam.counter();   // Counts also what passes between two loops.

goals.reset();
Field.mark("shot");                                   // A moment for a stopwatch and for the recording.
// ... two seconds later ...
Field.lamp("goal/strip").show(goals.get() > 0 ? "green" : "blink red");
double flight = Field.stopwatch("shot-to-goal").last(0);
```

**Python:**

```python
import galaxia_field as field

beam = field.sensor("goal/beam")
goals = beam.counter()          # Once, when the robot starts.

goals.reset()
field.mark("shot")
# ... two seconds later ...
field.lamp("goal/strip").show("green" if goals.get() > 0 else "blink red")
flight = field.stopwatch("shot-to-goal").last(0)
```

It works with commands too: `new Trigger(Field.sensor("goal/beam")::isOn)`.

Two whole examples: a [shot counter](https://github.com/Galaxia5987/galaxia-fms/blob/main/examples/robot-shot-counter/README.md) and a [cycle timer](https://github.com/Galaxia5987/galaxia-fms/blob/main/examples/robot-cycle-timer/README.md).

## 3. Switch it on at the field

1. Open **Run → Programming**. Press **Share with the robot**. You should see **Connected**.
2. Under **Lamps, lights and sounds**, tick **Robot code may switch it** for each light your code uses.
3. Let something pass the sensor. Its count goes up on the page, and your code sees it.

![The Programming page with the robot connected, two sensors with their counts, and a light strip that robot code may switch](../images/robot/programming-page.jpg)

This needs the permission to set up devices or to put code on the robot ([accounts](../accounts.md)).

## What to know

- **Without the field** sensors read as nothing, lamps and marks do nothing, and the library neither throws nor waits. So the code can stay in.
- **Without news for 1.5 seconds** every sensor reads as nothing: off, no text, or the number you give for that case. `Field.isConnected()` and a
  sensor's `isOnline()` tell that from a real "off". A counter keeps what it has counted.
- **A sensor is late** by the network and the robot's loop ([how much](../programming.md#how-exact)).
- **Nothing that moves.** Robot code can ask for lamps, displays and sounds. A gate or a motor is always refused.
- `Field.isStopPressed()` is news and no safety. It is false also when nothing is heard.
- While a qualification or playoff match is loaded, Galaxia does not connect to the robot at all.

## Which code is on the robot

With this the Robot page, the recordings and [the journal](../code-journal.md) say which commit ran.

**Java and Kotlin:** copy [galaxia-build.gradle](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/robot/java/galaxia-build.gradle) beside `build.gradle`, and add this as its last line:

```groovy
apply from: "galaxia-build.gradle"
```

Code that uses nothing else of the library calls `Field.start()` once, in the robot's constructor.

**Python:** call `field.start()` once, in the robot's `__init__`. It takes what RobotPy notes at a deploy, so in the simulator it says nothing.

Everybody who reaches the robot can read these facts, also at a competition. So the names of the computer and its user are left out unless
you switch them on (`withNames = true` in the gradle file, `field.start(names=True)` in Python).

## At home, without the field

`tools/pretend-field` is a small program that stands in for the field beside the WPILib simulator. It needs [Go](https://go.dev/dl/) and
a copy of [the repository](https://github.com/Galaxia5987/galaxia-fms).

1. On the computer with the simulator, in the repository's folder: `go run ./tools/pretend-field`. A page opens, at `http://localhost:8790`.
2. Start **Simulate Robot Code** in WPILib. The page connects by itself.
3. The sensors that your code reads appear on the page. Click one to let something pass. Lamps, sounds and marks of your code show below.

![The pretend field's page, with sensors to click and the lamps that the code asked for](../images/pretend-field.jpg)

A sensor can come on by itself some time after a mark, only some of the times, so a shooter test runs without a hand. **Try without a field**
shows what your code does at a competition. Sensors and stopwatches are kept for the next time; `-file pretend-field.json` in the robot project
shares them with the team.

It connects only to a program on the same computer: a real robot must not take clicks for the field's sensors.

## If it does not work

| What you see | Do |
|---|---|
| The page says **Not shared**, or does not become **Connected** | Press **Share with the robot**. If the Robot page is not connected either, [start there](../robot-data.md#the-first-time) |
| A lamp stays dark | `Field.problem()` and the page say why. Mostly nobody ticked **Robot code may switch it** |
| A relay or a pwm output is refused | Somebody who sets up devices has to tick **It is a lamp or the like. Nothing on it moves.** |
| The page says that the field has no such thing | The name in the code is not that of a device. Copy it from the page |
| The code does not compile: `org.wpilib` not found | The project is older than WPILib 2027 |

## Next

- Every function: [the libraries](../sdk/index.md)
- [The topics on NetworkTables](../programming.md#the-topics), for AdvantageScope, Elastic or a language without a library
- [Measure without code](../programming.md#measurements) whether a change made the robot faster
