---
title: Robot code
description: The Galaxia library for robot code in Java, Kotlin and Python - where the file goes, and the smallest program.
---

# Robot code

How to put Galaxia's library into a robot project, so that the code reads the field's sensors and asks for its lamps while you
work on the robot. This is only the short start. The whole guide is
[The field in your robot code](https://galaxia5987.github.io/galaxia-fms/robot/field-in-code/).

> [!NOTE]
> **Tried in simulation only.** Both libraries, Java and Python, ran on WPILib's own NetworkTables 2027.1 beta against the FMS's
> code and against the pretend field. They have not run on a real robot yet. Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>.

> [!IMPORTANT]
> The robot must play without it. At a competition there is no such field: then sensors read as nothing, and lamps do nothing. A sensor of
> the field must never be the only thing that ends a movement, and nothing here stops a robot.

## What you need

A robot project for **WPILib 2027** (`org.wpilib`), or **RobotPy 2027.1**. A project of 2026 (`edu.wpi.first`) cannot use it.

## 1. Copy one file

| Language | File | Goes to |
|---|---|---|
| Java, Kotlin | [Field.java](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/robot/java/galaxia/Field.java) | `src/main/java/galaxia/Field.java`, also in a Kotlin project |
| Python | [galaxia_field.py](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/robot/python/galaxia_field.py) | beside `robot.py` |

Nothing in it has to be changed. There is no vendor library to add.

## 2. The smallest program

It lights a strip at the goal green while something breaks the beam. The names, such as `goal/beam`, stand on
**Run → Programming**: the device's id, then the channel's.

In Java:

```java
package frc.robot;

import galaxia.Field;
import org.wpilib.framework.TimedRobot;

public class Robot extends TimedRobot {
  private final Field.Sensor beam = Field.sensor("goal/beam");
  private final Field.Lamp strip = Field.lamp("goal/strip");

  @Override
  public void robotPeriodic() {
    strip.show(beam.isOn() ? "green" : "off");
  }
}
```

In Python:

```python
import galaxia_field as field
import wpilib


class MyRobot(wpilib.TimedRobot):
    def __init__(self):
        super().__init__()
        field.start()  # Tells the field which code this is.
        self.beam = field.sensor("goal/beam")
        self.strip = field.lamp("goal/strip")

    def robotPeriodic(self):
        self.strip.show("green" if self.beam.is_on() else "off")
```

Kotlin uses the Java file as it is: `private val beam = Field.sensor("goal/beam")`.

Somebody has to allow the lamp once, on **Run → Programming**: [Switch it on at the field](https://galaxia5987.github.io/galaxia-fms/robot/field-in-code/#3-switch-it-on-at-the-field). `Field.problem()` says so when it is not allowed. Anything that
could move is refused.

## The rest

[The field in your robot code](https://galaxia5987.github.io/galaxia-fms/robot/field-in-code/) is the whole guide: count shots, switch it on at the field, say which code is on the robot, and
try it at home with the pretend field. [Every function](robot-code-reference.md) is the reference.

## If it does not work

| You see | Do this |
|---|---|
| `isConnected()` is always false | Is **Share with the robot** on, on **Run → Programming**? Does the computer with the FMS reach the robot? |
| A sensor always reads as off | Is its name the one on **Run → Programming**? `isOnline()` is false when its device is away |
| A lamp stays dark | Look at `Field.problem()`, and allow the lamp on **Run → Programming** |
| `package org.wpilib... does not exist` | The project is not for WPILib 2027 |

## Next

- [The field in your robot code](https://galaxia5987.github.io/galaxia-fms/robot/field-in-code/), the whole guide
- [Every function of this library](robot-code-reference.md)
- [A shot counter and a cycle timer](examples.md#for-robot-code)
- [The topics on NetworkTables](../programming.md#the-topics), for AdvantageScope and Elastic
