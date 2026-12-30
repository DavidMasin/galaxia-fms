# A robot that logs with DogLog

A whole robot project for WPILib 2027 whose program only logs, the way Galaxia's recordings and DogLog Studio get the most out
of it. It moves nothing. What each line is for stands in [docs/programming.md](../../docs/programming.md#logging-with-doglog).

| File | What to take from it |
|------|----------------------|
| [Robot.java](src/main/java/frc/robot/Robot.java) | The lines for your own `Robot.java` |
| [Moment.java](src/main/java/frc/robot/Moment.java) | A light strip that flashes when the robot is enabled, and the value `Moment/Light` beside it, to see that a film and a log are lined up |
| [RobotTest.java](src/test/java/frc/robot/RobotTest.java) | Runs the program in WPILib's simulation with a field attached, and reads its values over the network and from its file |

**Take the lines into your own project** rather than building on this one. Only two things here differ from WPILib's own
template: the last lines of `build.gradle`, which take the field's library from [sdk/robot](../../sdk/robot/), and DogLog in
`vendordeps/`.

To try it on a robot: put your team's number into `.wpilib/wpilib_preferences.json`, a light strip on SmartIO port 0 (or
change `LIGHT_PORT` and `LIGHTS`), and deploy it from WPILib's VS Code. Without a strip the values are the same.

## Building and testing it

With Java 25, such as the one of WPILib 2027, and the internet the first time:

```
./gradlew build
```

It uses WPILib 2027.1-1.0-beta and DogLog 2027.6.0. After an update of either, a test that fails says that the guide needs a
look too.
