# The field's library for robot code

**The guide is on the documentation site: [Robot code](https://galaxia5987.github.io/galaxia-fms/sdk/robot-code/).**

Reads the practice field's sensors from robot code, and asks for its lamps, displays and sounds, over the NetworkTables of the
robot. Galaxia's side is Run → Programming; the guide is [docs/programming.md](../../docs/programming.md#robot-code). MIT licence.

**It needs WPILib 2027** (`org.wpilib`), or RobotPy 2027.1. A robot project of 2026 (`edu.wpi.first`) cannot use it.

| For | Copy | To |
|-----|------|----|
| Java, Kotlin (WPILib 2027) | [java/galaxia/Field.java](java/galaxia/Field.java) | `src/main/java/galaxia/Field.java`, also in a Kotlin project |
| Python (RobotPy 2027.1 or later) | [python/galaxia_field.py](python/galaxia_field.py) | beside `robot.py`; `import galaxia_field as field` |

Without a field, at a competition or at home, sensors read as nothing, lamps and marks do nothing, and nothing throws or waits.
The library has no thread of its own.

## What there is

| Java, Kotlin | Python | What |
|--------------|--------|------|
| `Field.isConnected()` | `is_connected()` | The field spoke in the last 1.5 seconds |
| `Field.sensor("goal/beam")` | `sensor("goal/beam")` | A sensor. Keep it, or ask every time: it is the same one |
| `.isOnline()` | `.is_online()` | Its device is connected |
| `.isOn()` | `.is_on()` | On, such as a broken beam; false when its device is away |
| `.value(-1)` | `.value(-1)` | A number, or the given one when its device is away |
| `.text()` | `.text()` | The last text, or `""` |
| `.counter()` with `.get()`, `.reset()` | the same | How often it came on since. Make it when the robot starts, not at the shot |
| `Field.lamp("goal/strip")` | `lamp("goal/strip")` | A lamp, light strip or display. Every method may be called in every loop |
| `.on()`, `.off()`, `.set(0.5)` | the same | A lamp, a brightness, or a number on a display |
| `.show("blink red 200")` | the same | Lights in words, or a text on a display |
| `.giveBack()` | `.give_back()` | The field shows on it what it would without robot code |
| `Field.play("goal/horn", "buzzer")` | `play(...)` | Plays a sound once |
| `Field.mark("shot")` | `mark("shot")` | A moment, for a stopwatch and for the field's recording of the robot |
| `Field.mark("shooting", isShooting)` | `mark("shooting", on)` | Something that lasts. May be called in every loop |
| `Field.stopwatch("id")` with `.last(0)`, `.isNew()` | `.last(0)`, `.is_new()` | What a stopwatch of the page measured; true once after each new run |
| `Field.measurement("id")` | `measurement("id")` | The same for the other measurements of the page, for a Galaxia that has them |
| `Field.isStopPressed()` | `is_stop_pressed()` | News, and no safety: only the Driver Station stops the robot |
| `Field.problem()` | `problem()` | Why the field refused the last thing, such as a lamp nobody has allowed |

It works with the commands as well: `new Trigger(Field.sensor("goal/beam")::isOn)`.

A mark's name has letters, digits, dashes and underscores; anything else becomes a dash.

## Which code is on the robot

**Java and Kotlin:** copy [java/galaxia-build.gradle](java/galaxia-build.gradle) beside `build.gradle` and add as its last line:

```groovy
apply from: "galaxia-build.gradle"
```

Every build then carries the project's name, the Git commit with its message and branch, whether something was not committed, and
the time. The library tells the field with its first use; code that uses nothing else calls
`Field.start()` once.

**Python:** `field.start()` once, in the robot's `__init__`. It takes what RobotPy notes at a deploy, so there is nothing in the
simulator.

**Everybody who reaches the robot can read these facts, also at a competition.** So the names of the
computer and its user are left out. To see whose code is on the robot, set `withNames = true` in the gradle file, or call
`field.start(names=True)`.

What the program logs besides, with DogLog: [the programmers' page](../../docs/programming.md#logging-with-doglog).

## At home

[tools/pretend-field](../../tools/pretend-field/) stands in for the field beside the simulator. See
[docs/programming.md](../../docs/programming.md#at-home-without-the-field).

## Trying a change of the library

`go test ./sdk/robot` compares the topics of the two libraries. With WPILib at hand it also runs [test/Try.java](test/Try.java) and
[test/try.py](test/try.py) on WPILib's own NetworkTables, once against the code of the Programming page and once against the
pretend field. Give it the two commands; it adds a port:

```bash
export LD_LIBRARY_PATH=<folder with the .so files>
export GALAXIA_TRY_JAVA="java --enable-native-access=ALL-UNNAMED -Djava.library.path=<the same> -cp <jars>:<classes> Try"
export GALAXIA_TRY_PYTHON="<python with pyntcore> $PWD/sdk/robot/test/try.py"
go test -count=1 ./sdk/robot
```

The jars (`ntcore-java`, `wpiutil-java`, `wpinet-java`, `datalog-java`) and the libraries (`ntcore-cpp` and so on,
`linuxx86-64.zip`) are at `https://frcmaven.wpi.edu/artifactory/release/org/wpilib/`. They need Java 25.
