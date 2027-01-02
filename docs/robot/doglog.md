---
title: Log with DogLog on the robot
description: The lines that make a robot program log for Galaxia, AdvantageScope and DogLog Studio, where the values go and what each line costs.
---

# Log with DogLog on the robot

For Java programmers. What the robot's program logs is what you can look at later: on [the Robot page](../robot-data.md), beside a film, and in
DogLog Studio. A program that logs nothing leaves a recording that says when the robot was enabled and little else.

> [!NOTE]
> **Tried in simulation only**, with DogLog 2027.6.0 and WPILib 2027.1-1.0-beta and a field attached. It has not run on a real SystemCore yet: the
> folders, the deleting and what is only in the file were read in the sources. [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

You need WPILib 2027 and [DogLog](https://doglog.dev) 2027.2 or newer. All of it is in a project that builds,
[examples/robot-doglog](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples/robot-doglog).

## The lines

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

5. At the start of autonomous, its name. Later you can find all the runs of the same one:

    ```java
    DogLog.log("Auto", autonomousCommand.getName()); // In autonomousInit, before it is scheduled.
    ```

The names `SystemStats/BatteryVoltage`, `SystemStats/BrownedOut` and `LoopMs` are the ones that
[the check of the robot](../robot-data.md#what-the-program-has-to-publish) looks for. `LoopMs` in the example is the time of
`robotPeriodic` alone, which is where commands run; what stands in `teleopPeriodic` is not in it.

## See that it works

1. Turn the robot on and open **Run → Robot**. Under **All values**, search for `Telemetry`. Your names are there, such as
   `/Telemetry/Arm/Angle`.
2. Under **Before you drive**, **Check the robot** says **The program's own values** when the program publishes none.
3. Enable the robot for a few seconds. A recording appears in the list, with your values and the code's version.

## Where the values go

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

## What each line costs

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

## Is the film in step with the log?

Galaxia lines them up by itself. To see for yourself, something has to happen that both a camera and the log know:

- **Without any parts:** the Robot Signal Light goes from steady to blinking when the robot is enabled. In the log that is the
  moment `/DriverStation/ControlWord` changes.
- **Better, a light strip on the robot:** [Moment.java](https://github.com/Galaxia5987/galaxia-fms/blob/main/examples/robot-doglog/src/main/java/frc/robot/Moment.java) flashes it white for a third of a
  second at each enable and when the driver presses Start, and logs `Moment/Light` in the same loop. The light must come on in the
  picture where the value turns true, or one or two pictures after it.

Nothing moves for this, so it needs no room around the robot.

## Without a robot

`go run ./tools/pretend-robot -logs robot-logs` says over the network what such a program says, enables itself again and
again, and writes the robot's own file into the folder `robot-logs`. `-fms` attaches a field, `-match DEMO_P3` a match, and
`-year 2026` makes it speak as programs up to 2026 did.

## Next

- [Which values the check of the robot knows](../robot-data.md#what-the-program-has-to-publish)
- [Send every recording to DogLog](../doglog.md), with its films
- [Look at a run again](replay.md)
